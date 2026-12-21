package feedback

import (
	"context"
	crand "crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

const primaryFeedbackHost = "feedback.zixianz.com"
const legacyFeedbackHost = "rimarcho-feedback.toumanlin.workers.dev"

type deliveryDo func(*http.Request) (*http.Response, error)

func officialDelivery(endpoint string) (*url.URL, bool) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" ||
		u.RawQuery != "" || u.Fragment != "" || (u.Path != "/report" && u.Path != "/report/v2") ||
		(u.Hostname() != primaryFeedbackHost && u.Hostname() != legacyFeedbackHost) {
		return nil, false
	}
	u.Path = "/report/v2"
	return u, true
}

func strictClient(transport http.RoundTripper) *http.Client {
	client := *http.DefaultClient
	if transport != nil {
		client.Transport = transport
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &client
}

func reachabilityError(err error) bool {
	var cert *tls.CertificateVerificationError
	var hostname x509.HostnameError
	var unknown x509.UnknownAuthorityError
	var rejected *tls.ECHRejectionError
	if errors.As(err, &cert) || errors.As(err, &hostname) || errors.As(err, &unknown) || errors.As(err, &rejected) {
		return false
	}
	var timeout net.Error
	var dns *net.DNSError
	var errno syscall.Errno
	if errors.As(err, &errno) && slices.Contains(platformUnreachable, errno) {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ENETUNREACH) ||
		errors.Is(err, syscall.EHOSTUNREACH) || errors.As(err, &dns) ||
		(errors.As(err, &timeout) && timeout.Timeout())
}

type echBootstrap struct {
	config []byte
	expiry time.Time
	peer   string
	// source and band say how the configuration was fetched ("tcp" or "quic") and how long
	// that took (researchBand), for a Transport Research study that reuses it.
	source, band string
}

var echCache = struct {
	sync.Mutex
	byHost map[string]echBootstrap
}{byHost: make(map[string]echBootstrap)}

func parseECHBootstrap(r io.Reader, host string, now time.Time) (echBootstrap, bool) {
	var body struct {
		Version int    `json:"version"`
		Host    string `json:"host"`
		Source  string `json:"source"`
		List    string `json:"ech_config_list"`
		Issued  int64  `json:"issued_at"`
		Expiry  int64  `json:"expires_at"`
	}
	b, err := io.ReadAll(io.LimitReader(r, 8193))
	if err != nil || len(b) > 8192 || json.Unmarshal(b, &body) != nil || body.Version != 1 ||
		body.Host != host || (body.Source != "cloudflare-doh" && body.Source != "google-doh") ||
		body.Issued <= 0 || body.Issued > now.Unix()+15 || body.Expiry <= now.Unix() ||
		body.Expiry-body.Issued < 1 || body.Expiry-body.Issued > 60 {
		return echBootstrap{}, false
	}
	cfg, err := base64.StdEncoding.Strict().DecodeString(body.List)
	if err != nil || len(cfg) < 6 || len(cfg) > 3072 || int(cfg[0])*256+int(cfg[1]) != len(cfg)-2 {
		return echBootstrap{}, false
	}
	return echBootstrap{config: cfg, expiry: time.Unix(body.Expiry, 0)}, true
}

func h3Direct(host, peer string, cfg []byte) *http3.Transport {
	return &http3.Transport{
		TLSClientConfig: tlsFor(host, cfg),
		QUICConfig:      &quic.Config{Versions: []quic.Version{quic.Version1}},
		Dial: func(ctx context.Context, addr string, tc *tls.Config, qc *quic.Config) (*quic.Conn, error) {
			if peer != "" {
				addr = net.JoinHostPort(peer, "443")
			}
			// A completed QUIC handshake, never a 0-RTT POST.
			return quic.DialAddr(ctx, addr, tc, qc)
		},
	}
}

// h3Noise dials like h3Direct after one random datagram of 16 to 64 bytes from the same UDP
// socket and a pause of 10 to 20 ms (17 §2.2 quic-noise): the first packet of the flow is then
// not a QUIC Initial. A QUIC server drops what it cannot parse.
func h3Noise(peer string) func(context.Context, string, *tls.Config, *quic.Config) (*quic.Conn, error) {
	return func(ctx context.Context, addr string, tc *tls.Config, qc *quic.Config) (*quic.Conn, error) {
		if peer != "" {
			_, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			addr = net.JoinHostPort(peer, port)
		}
		to, err := net.ResolveUDPAddr("udp", addr)
		if err != nil {
			return nil, err
		}
		udp, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4zero}) // as quic.DialAddr binds
		if err != nil {
			return nil, err
		}
		noise := make([]byte, 16+rand.IntN(49))
		_, _ = crand.Read(noise)
		if _, err = udp.WriteTo(noise, to); err == nil {
			time.Sleep(10*time.Millisecond + rand.N(10*time.Millisecond))
			var c *quic.Conn
			if c, err = quic.Dial(ctx, udp, to, tc, qc); err == nil {
				context.AfterFunc(c.Context(), func() { udp.Close() })
				return c, nil
			}
		}
		udp.Close()
		return nil, err
	}
}

func tcpECHDirect(host, peer string, cfg []byte) *http.Transport {
	return netcfg.FeedbackTCP(tlsFor(host, cfg), peer)
}

// tlsFor is the TLS configuration for host: the mainland ingress's pinned one, or the
// system's CAs and host's name with the ECH configuration cfg.
func tlsFor(host string, cfg []byte) *tls.Config {
	if host != "" && host == MainlandHost && MainlandPin != "" {
		return mainlandTLS(MainlandPin)
	}
	return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS13, EncryptedClientHelloConfigList: cfg}
}

func bootstrapH3(ctx context.Context, u *url.URL, peer, agent string) (echBootstrap, error) {
	h3 := h3Direct(u.Hostname(), peer, nil)
	defer h3.Close()
	target := *u
	target.Path = "/ech-config"
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return echBootstrap{}, err
	}
	req.Header.Set("User-Agent", agent)
	start := time.Now()
	res, err := strictClient(h3).Do(req)
	if err != nil {
		return echBootstrap{}, err
	}
	defer res.Body.Close()
	boot := echBootstrap{peer: peer}
	if res.StatusCode == http.StatusOK {
		if b, valid := parseECHBootstrap(res.Body, u.Hostname(), time.Now()); valid {
			b.peer, b.source, b.band = peer, "quic", researchBand(time.Since(start))
			boot = b
		}
	}
	return boot, nil // HTTP/3 worked even when no config is currently served.
}

// Failing system DNS is not a reason to hard-code an edge IP. Only authenticated
// resolver answers for the exact official hostname may supply a one-attempt hint.
func publicAddressHints(ctx context.Context, host, agent string) []string {
	if host != primaryFeedbackHost && host != legacyFeedbackHost {
		return nil
	}
	type dnsAnswer struct {
		Status int `json:"Status"`
		Answer []struct {
			Name string `json:"name"`
			Type int    `json:"type"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	var hints []string
	for _, origin := range []string{"https://cloudflare-dns.com/dns-query", "https://dns.google/resolve"} {
		call, cancel := context.WithTimeout(ctx, 2*time.Second)
		req, _ := http.NewRequestWithContext(call, http.MethodGet, origin+"?type=A&name="+url.QueryEscape(host), nil)
		req.Header.Set("User-Agent", agent)
		req.Header.Set("Accept", "application/dns-json")
		res, err := strictClient(nil).Do(req)
		if err == nil {
			var d dnsAnswer
			if res.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(res.Body, 32768)).Decode(&d) == nil && d.Status == 0 {
				for _, a := range d.Answer {
					ip, err := netip.ParseAddr(a.Data)
					if err == nil && a.Type == 1 && ip.Is4() && ip.IsGlobalUnicast() && !ip.IsPrivate() &&
						strings.EqualFold(strings.TrimSuffix(a.Name, "."), host) && !slices.Contains(hints, ip.String()) {
						hints = append(hints, ip.String())
					}
				}
			}
			res.Body.Close()
		}
		cancel()
		if len(hints) > 0 {
			break
		}
	}
	return hints[:min(len(hints), 2)]
}

func (r deliveryRequest) alternate(ctx context.Context) (deliveryResponse, error) {
	host := r.endpoint.Hostname()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.endpoint.String(), nil)
	proxy, err := netcfg.ProxyFor(req)
	if err != nil || proxy != nil {
		return deliveryResponse{}, errProxyDelivery
	}
	echCache.Lock()
	boot := echCache.byHost[host]
	echCache.Unlock()
	if time.Now().Before(boot.expiry) {
		if res, err := r.sendECH(ctx, boot); err == nil || !reachabilityError(err) {
			return res, err
		}
		return r.sendH3(ctx, boot.peer, boot.config)
	}
	boot, err = bootstrapH3(ctx, r.endpoint, "", r.agent)
	if err != nil && reachabilityError(err) {
		for _, peer := range publicAddressHints(ctx, host, r.agent) {
			boot, err = bootstrapH3(ctx, r.endpoint, peer, r.agent)
			if err == nil || !reachabilityError(err) {
				break
			}
		}
	}
	if err != nil {
		return deliveryResponse{}, err
	}
	if len(boot.config) > 0 && time.Now().Before(boot.expiry) {
		echCache.Lock()
		echCache.byHost[host] = boot
		echCache.Unlock()
		res, err := r.sendECH(ctx, boot)
		if err == nil || !reachabilityError(err) {
			return res, err
		}
		// Do not silently retry without ECH once a valid configuration was used.
		return r.sendH3(ctx, boot.peer, boot.config)
	}
	return r.sendH3(ctx, boot.peer, nil)
}

var errProxyDelivery = errors.New("feedback transport must use the configured proxy")

func (r deliveryRequest) sendECH(ctx context.Context, boot echBootstrap) (deliveryResponse, error) {
	tr := tcpECHDirect(r.endpoint.Hostname(), boot.peer, boot.config)
	defer tr.CloseIdleConnections()
	return r.roundTrip(ctx, strictClient(tr).Do, 5*time.Second)
}

func (r deliveryRequest) sendH3(ctx context.Context, peer string, cfg []byte) (deliveryResponse, error) {
	h3 := h3Direct(r.endpoint.Hostname(), peer, cfg)
	defer h3.Close()
	return r.roundTrip(ctx, strictClient(h3).Do, 6*time.Second)
}

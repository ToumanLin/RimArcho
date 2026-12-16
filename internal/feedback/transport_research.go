package feedback

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"slices"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

const researchOrigin = "https://" + primaryFeedbackHost
const researchAgent = "RimArcho-Transport-Research/1"

// MainlandHost is the mainland ingress's host name (feedback-relay/ingress, 17 §2.2
// "Mainland ingress"): a Transport Research target of its own and, when the player allows
// it, the feedback route after the relay failed. Empty turns both off. Tests set it to a
// local server.
//
// It is the VPS's IP address, not a name: a domain without an ICP filing is blocked by
// name (SNI) on a mainland server, and a connection to an address names nothing. TLS is
// checked against MainlandPin, the server's key, instead of a CA (mainlandTLS).
//
// The address is not written out (mainlandAddr): text and binary searches for it find
// nothing. That stops scrapers, not a reader of this code or of the player's traffic.
var MainlandHost = mainlandAddr("7927d80d")

// MainlandPin is the base64 SHA-256 of the ingress certificate's public key (SPKI). The key
// lives only on the VPS (/etc/rimarcho-ingress/key.pem) and must not change while releases
// carry this pin.
var MainlandPin = "ZIBfU6pkpvSYHeRLQdpgm0lebr6EvQPawHTUsg1bIrw="

// MainlandTarget names studies of MainlandHost. A study's target is its stratum: the
// collector counts each target under its own bins and never adds one to another.
const MainlandTarget = "bj"

// TransportStudy carries the daily ID only for automatic dual opt-in reports (17 §2.2).
type TransportStudy struct {
	Family    string         `json:"family,omitempty"`
	Alternate *ResearchTrial `json:"alternate,omitempty"`
	First     string         `json:"first,omitempty"`

	InstallID     string           `json:"install_id,omitempty"`
	Beijing       string           `json:"beijing,omitempty"`
	LanguageGroup string           `json:"lang_group,omitempty"`
	Target        string           `json:"target,omitempty"`
	Sample        string           `json:"sample,omitempty"`
	Version       int              `json:"version"`
	DNS           string           `json:"dns"`
	Config        string           `json:"config"`
	DNSLatency    string           `json:"dns_latency"`
	ConfigLatency string           `json:"config_latency"`
	Trials        [4]ResearchTrial `json:"trials"`
	// Extra holds version 2's further TCP legs (studyLegs[4:]): the relay's study has them,
	// the mainland ingress's (no server name, one port) omits them.
	Extra []ResearchTrial `json:"extra,omitempty"`
}

// researchLeg is one way a trial reaches the target.
type researchLeg struct {
	quic  bool
	ech   bool
	port  string // empty: 443
	split bool   // the ClientHello in two TLS records, cut inside the server name
}

// studyLegs fixes wire slots, not execution order. Shuffle within the main
// and extra groups separately to preserve baseline comparability (17 §2.2).
var studyLegs = [...]researchLeg{{}, {quic: true}, {ech: true}, {quic: true, ech: true}, {port: "8443"}, {split: true}}

// ExtraLegNames name studyLegs[4:] on the wire's bins (feedback-relay/transport-research.mjs).
var ExtraLegNames = [...]string{"tcp-8443", "tcp-split"}

type ResearchTrial struct {
	HTTP      string `json:"http,omitempty"`
	Stage     string `json:"stage"`
	Result    string `json:"result"`
	Latency   string `json:"latency"`
	Handshake string `json:"handshake_latency,omitempty"`
	Headers   string `json:"headers_latency,omitempty"`
}

func newStudy() TransportStudy {
	s := TransportStudy{Version: 3, DNS: "error", Config: "skipped", ConfigLatency: "none"}
	for i := range s.Trials {
		s.Trials[i] = ResearchTrial{Stage: "skipped", Result: "skipped", Latency: "none"}
	}
	return s
}

// RunTransportStudy compares TCP, QUIC v1, TCP+ECH, QUIC v1+ECH against
// the official relay, pairing plain QUIC across families when available. It does not upload.
func RunTransportStudy(ctx context.Context) TransportStudy {
	q, cancel := context.WithTimeout(ctx, studyBudget)
	defer cancel()
	return studyHost(q, primaryFeedbackHost)
}

// RunTransportStudies runs the relay's study, then one per further target (MainlandHost
// once it is set), each against its own host with the same budgets. Each comes back as a
// study of its own, to be sent on its own: the relay includes the two comparable Beijing outcomes.
func RunTransportStudies(ctx context.Context) []TransportStudy {
	return runStudies(ctx, studyHost)
}

// studyBudget bounds one target's study. Each target has its own, and each upload its own
// (uploadTransportStudy), so a target that hangs never takes another's time.
var studyBudget = 45 * time.Second

func runStudies(ctx context.Context, study func(context.Context, string) TransportStudy) []TransportStudy {
	one := func(host string) TransportStudy {
		q, cancel := context.WithTimeout(ctx, studyBudget)
		defer cancel()
		return study(q, host)
	}
	out := []TransportStudy{one(primaryFeedbackHost)}
	if MainlandHost != "" && ctx.Err() == nil {
		s := one(MainlandHost)
		s.Target = MainlandTarget
		// Carry the two comparable outcomes in the relay report itself. Never join by ID or day.
		slot := func(t ResearchTrial) string {
			switch t.Result {
			case "ok":
				return "ok"
			case "skipped", "":
				return "skip"
			default:
				return "fail"
			}
		}
		out[0].Beijing = slot(s.Trials[0]) + "/" + slot(s.Trials[1])
		out = append(out, s)
	}
	return out
}

type studyPeers struct{ primary, alternate string }

// Keep resolver preference for all existing legs. Never send an address on the wire.
func selectStudyPeers(addrs []net.IPAddr) (studyPeers, error) {
	var peers studyPeers
	for _, a := range addrs {
		ip := a.IP
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || a.Zone != "" {
			continue
		}
		if peers.primary == "" {
			peers.primary = ip.String()
			continue
		}
		if (ip.To4() == nil) != (net.ParseIP(peers.primary).To4() == nil) {
			peers.alternate = ip.String()
			break
		}
	}
	if peers.primary == "" {
		return peers, errors.New("no public address")
	}
	return peers, nil
}

func studyHost(ctx context.Context, host string) TransportStudy {
	s := runTransportStudy(ctx, func(ctx context.Context) (studyPeers, error) {
		addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return studyPeers{}, err
		}
		return selectStudyPeers(addrs)
	}, func(ctx context.Context, peer string) (echBootstrap, string) {
		return studyConfig(ctx, host, peer)
	}, func(ctx context.Context, peer string, leg researchLeg, cfg []byte) ResearchTrial {
		return studyTrial(ctx, host, peer, leg, cfg)
	}, host == primaryFeedbackHost)
	s.LanguageGroup = NetworkLanguageGroup()
	return s
}

// TransportResearchIsDirect respects the configured proxy for automatic studies: every
// target must be reached directly.
func TransportResearchIsDirect() bool {
	for _, host := range []string{primaryFeedbackHost, MainlandHost} {
		if host == "" {
			continue
		}
		req, _ := http.NewRequest(http.MethodGet, "https://"+host+"/health", nil)
		if proxy, err := netcfg.ProxyFor(req); err != nil || proxy != nil {
			return false
		}
	}
	return true
}

func runTransportStudy(ctx context.Context, resolve func(context.Context) (studyPeers, error),
	config func(context.Context, string) (echBootstrap, string),
	trial func(context.Context, string, researchLeg, []byte) ResearchTrial, extra bool) TransportStudy {
	s := newStudy()
	if extra {
		s.Extra = make([]ResearchTrial, len(ExtraLegNames))
		for i := range s.Extra {
			s.Extra[i] = ResearchTrial{Stage: "skipped", Result: "skipped", Latency: "none"}
		}
	}
	start := time.Now()
	q, cancel := context.WithTimeout(ctx, 3*time.Second)
	peers, err := resolve(q)
	s.DNSLatency = researchBand(time.Since(start))
	if researchFailure(err) == "timeout" {
		s.DNS = "timeout"
	}
	cancel()
	if err != nil || ctx.Err() != nil {
		return s
	}
	peer := peers.primary
	s.Family = "v4"
	if net.ParseIP(peer).To4() == nil {
		s.Family = "v6"
	}
	if peers.alternate != "" {
		skipped := s.Trials[1]
		s.Alternate = &skipped
		s.First = s.Family
		if rand.IntN(2) == 0 {
			s.First = otherFamily(s.Family)
		}
	}
	s.DNS = "ok"
	start = time.Now()
	boot, source := config(ctx, peer)
	s.Config = source
	s.ConfigLatency = researchBand(time.Since(start))
	// Keep the two QUIC observations adjacent and exchange their order at random.
	// Both use the existing five-second leg limit and the same target deadline.
	for _, i := range rand.Perm(len(s.Trials)) {
		if ctx.Err() != nil {
			break
		}
		if i == 1 && s.Alternate != nil {
			for _, family := range []string{s.First, otherFamily(s.First)} {
				if ctx.Err() != nil {
					break
				}
				if family == s.Family {
					s.Trials[i] = trial(ctx, peer, studyLegs[i], nil)
				} else {
					*s.Alternate = trial(ctx, peers.alternate, studyLegs[i], nil)
				}
			}
			continue
		}
		var use []byte
		if i >= 2 {
			if len(boot.config) == 0 || !time.Now().Before(boot.expiry) {
				continue
			}
			use = boot.config
		}
		s.Trials[i] = trial(ctx, peer, studyLegs[i], use)
	}
	for _, i := range rand.Perm(len(s.Extra)) {
		if ctx.Err() == nil {
			s.Extra[i] = trial(ctx, peer, studyLegs[4+i], nil)
		}
	}
	return s
}

func otherFamily(f string) string {
	if f == "v4" {
		return "v6"
	}
	return "v4"
}

// studyConfig asks the target for its ECH configuration. A target without one (the
// mainland ingress serves none) gives "unavailable", and its ECH trials are skipped, not
// counted as failures.
func studyConfig(ctx context.Context, host, peer string) (echBootstrap, string) {
	u, _ := url.Parse("https://" + host)
	// Query only the same authenticated target. TCP is independent of the
	// availability of UDP so one failure need not suppress all ECH controls.
	t := tcpECHDirect(host, peer, nil)
	defer t.CloseIdleConnections()
	q, cancel := context.WithTimeout(ctx, 4*time.Second)
	req, _ := http.NewRequestWithContext(q, http.MethodGet, u.String()+"/ech-config", nil)
	req.Header.Set("User-Agent", researchAgent)
	res, err := strictClient(t).Do(req)
	if err == nil {
		if res.StatusCode == http.StatusOK {
			if b, ok := parseECHBootstrap(res.Body, host, time.Now()); ok {
				res.Body.Close()
				cancel()
				return b, "tcp"
			}
		}
		res.Body.Close()
	}
	cancel()
	if b, err := bootstrapH3(ctx, u, peer, researchAgent); err == nil && len(b.config) > 0 {
		return b, "quic"
	}
	return echBootstrap{}, "unavailable"
}

func studyTrial(ctx context.Context, host, peer string, leg researchLeg, cfg []byte) ResearchTrial {
	quic := leg.quic
	var rt http.RoundTripper
	origin := "https://" + host
	switch {
	case quic:
		t := h3Direct(host, peer, cfg)
		defer t.Close()
		rt = t
	case leg.port != "" || leg.split:
		split := ""
		if leg.split {
			split = host
		}
		if leg.port != "" {
			origin += ":" + leg.port
		}
		t := netcfg.StudyTCP(tlsFor(host, cfg), peer, leg.port, split)
		defer t.CloseIdleConnections()
		rt = t
	default:
		t := tcpECHDirect(host, peer, cfg)
		defer t.CloseIdleConnections()
		rt = t
	}
	q, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	start := time.Now()
	var tlsStart atomic.Bool
	var handshake atomic.Int64
	q = httptrace.WithClientTrace(q, &httptrace.ClientTrace{
		TLSHandshakeStart: func() { tlsStart.Store(true) },
		GotConn:           func(httptrace.GotConnInfo) { handshake.CompareAndSwap(0, int64(time.Since(start))+1) },
	})
	req, _ := http.NewRequestWithContext(q, http.MethodGet, origin+"/health", nil)
	req.Header.Set("User-Agent", researchAgent)
	res, err := strictClient(rt).Do(req)
	trace := ResearchTrial{}
	stage, result := "connect", researchFailure(err)
	if quic {
		stage = "quic-handshake"
	}
	if !quic && tlsStart.Load() {
		stage = "tls"
	}
	if ready := handshake.Load(); ready != 0 {
		stage = "headers"
		trace.Handshake = researchBand(time.Duration(ready - 1))
	}
	var reject *tls.ECHRejectionError
	if errors.As(err, &reject) {
		stage, result = "ech", "rejected"
	}
	if err == nil {
		switch res.ProtoMajor {
		case 1:
			if res.ProtoMinor == 1 {
				trace.HTTP = "h1"
			}
		case 2:
			trace.HTTP = "h2"
		case 3:
			trace.HTTP = "h3"
		}
		trace.Headers = researchBand(time.Since(start))
		defer res.Body.Close()
		var health struct {
			OK bool `json:"ok"`
		}
		b, readErr := io.ReadAll(io.LimitReader(res.Body, 4097))
		switch {
		case len(cfg) != 0 && (res.TLS == nil || !res.TLS.ECHAccepted):
			stage, result = "ech", "unconfirmed"
		case res.StatusCode != http.StatusOK:
			stage, result = "http", "status"
		case readErr != nil:
			stage, result = "body", researchFailure(readErr)
		case len(b) > 4096 || json.Unmarshal(b, &health) != nil || !health.OK:
			stage, result = "body", "invalid"
		default:
			stage, result = "body", "ok"
		}
	}
	trace.Stage, trace.Result, trace.Latency = stage, result, researchBand(time.Since(start))
	return trace
}

func researchBand(elapsed time.Duration) string {
	switch {
	case elapsed < 250*time.Millisecond:
		return "lt250ms"
	case elapsed < time.Second:
		return "lt1s"
	case elapsed < 3*time.Second:
		return "lt3s"
	}
	return "gte3s"
}

func researchFailure(err error) string {
	var timeout net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout():
		return "timeout"
	default:
		return "error"
	}
}

// SendTransportStudy sends one explicitly selected report. Decode only the
// fixed schema and re-encode it; no text from a report file goes out verbatim.
func SendTransportStudy(ctx context.Context, r io.Reader) error {
	var wire struct {
		Family    string         `json:"family,omitempty"`
		Alternate *ResearchTrial `json:"alternate,omitempty"`
		First     string         `json:"first,omitempty"`

		LanguageGroup string          `json:"lang_group,omitempty"`
		Target        string          `json:"target,omitempty"`
		Sample        string          `json:"sample,omitempty"`
		Version       int             `json:"version"`
		DNS           string          `json:"dns"`
		Config        string          `json:"config"`
		DNSLatency    string          `json:"dns_latency"`
		ConfigLatency string          `json:"config_latency"`
		Trials        []ResearchTrial `json:"trials"`
		Extra         []ResearchTrial `json:"extra,omitempty"`
	}
	b, err := io.ReadAll(io.LimitReader(r, 1537))
	if err != nil || len(b) > 1536 {
		return errors.New("invalid transport report")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&wire) != nil || d.Decode(new(any)) != io.EOF || len(wire.Trials) != 4 ||
		!validStudyLayout(wire.Version, wire.Target, wire.DNS, wire.Family, wire.First, wire.Alternate, wire.Extra) ||
		!slices.Contains([]string{"", "zh-Hans", "other"}, wire.LanguageGroup) ||
		!slices.Contains([]string{"", MainlandTarget}, wire.Target) ||
		!slices.Contains([]string{"ok", "timeout", "error"}, wire.DNS) ||
		!slices.Contains([]string{"tcp", "quic", "unavailable", "skipped"}, wire.Config) ||
		!validResearchBand(wire.DNSLatency) || wire.ConfigLatency != "none" && !validResearchBand(wire.ConfigLatency) {
		return errors.New("invalid transport report")
	}
	wire.Sample = "manual"
	legs := append(slices.Clone(wire.Trials), wire.Extra...)
	if wire.Alternate != nil {
		legs = append(legs, *wire.Alternate)
	}
	for _, t := range legs {
		if t.HTTP != "" && (wire.Version != 3 || !slices.Contains([]string{"h1", "h2", "h3"}, t.HTTP)) {
			return errors.New("invalid transport report")
		}
		if !slices.Contains([]string{"skipped", "connect", "quic-handshake", "tls", "ech", "headers", "http", "body"}, t.Stage) ||
			!slices.Contains([]string{"skipped", "canceled", "error", "timeout", "rejected", "unconfirmed", "status", "invalid", "ok"}, t.Result) ||
			(t.Latency != "none" && !validResearchBand(t.Latency)) ||
			(t.Handshake != "" && !validResearchBand(t.Handshake)) ||
			(t.Headers != "" && !validResearchBand(t.Headers)) {
			return errors.New("invalid transport report")
		}
	}
	b, _ = json.Marshal(wire)
	return uploadTransportStudy(ctx, researchOrigin, b)
}

func UploadTransportStudy(ctx context.Context, study TransportStudy) error {
	b, err := json.Marshal(study)
	if err != nil {
		return err
	}
	return uploadTransportStudy(ctx, researchOrigin, b)
}

const researchPath = "/transport-research/v1"

// uploadTransportStudy posts one study to the collector at origin and, when that could not
// be reached, once through the mainland ingress like the other uploads (mainlandRetry):
// a study is most worth having from a player who cannot reach the relay. Each try has its
// own time.
func uploadTransportStudy(ctx context.Context, origin string, b []byte) error {
	t := netcfg.FeedbackTCP(nil, "")
	defer t.CloseIdleConnections()
	status, err := postStudy(ctx, strictClient(t), origin+researchPath, b)
	if m := mainlandRetry(ctx, origin+researchPath, researchPath, err); m != "" {
		if s, mErr := postStudy(ctx, mainlandClient(), m, b); mErr == nil {
			status, err = s, nil
		}
	}
	if err != nil {
		return errors.New("transport report could not reach the collector; keep the file to retry")
	}
	if status != http.StatusNoContent {
		return fmt.Errorf("transport collector returned HTTP %d; keep the file to retry", status)
	}
	return nil
}

func postStudy(ctx context.Context, client *http.Client, endpoint string, b []byte) (int, error) {
	q, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(q, http.MethodPost, endpoint, bytes.NewReader(b))
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", researchAgent)
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return res.StatusCode, nil
}

func validResearchBand(s string) bool {
	return slices.Contains([]string{"lt250ms", "lt1s", "lt3s", "gte3s"}, s)
}

func validStudyLayout(v int, target, dns, family, first string, alt *ResearchTrial, extra []ResearchTrial) bool {
	if v != 3 {
		return family == "" && first == "" && alt == nil && (v == 1 && extra == nil || v == 2 && len(extra) == len(ExtraLegNames))
	}
	if target == MainlandTarget && (extra != nil || alt != nil) || target == "" && len(extra) != len(ExtraLegNames) {
		return false
	}
	if dns != "ok" {
		return family == "" && first == "" && alt == nil
	}
	return (family == "v4" || family == "v6") && (alt == nil && first == "" || alt != nil && (first == "v4" || first == "v6"))
}

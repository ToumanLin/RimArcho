// Package main is RimArcho's mainland ingress (17 §2.2 "Mainland ingress"): a small server
// on the Beijing VPS that answers the Transport Research health check like the feedback
// relay (feedback-relay/worker.mjs) and forwards exactly RimArcho's supported uploads to
// that relay. It is not a general proxy and never serves RimArcho downloads.
//
// Nothing is stored: a request body lives in memory only for the one forward, there is no
// queue, no access log and no file written (TestIngressWritesNothing). The client address is
// used only in memory for a per-client limit, under a key that changes on every start.
package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// route is one forwarded method and path. limit is the largest body in bytes: the Worker
// counts JavaScript string length (UTF-16 units), and one unit is at most three UTF-8 bytes,
// so three times its limit never refuses what the Worker would take; the Worker still applies
// its own. busy is the code a refused-for-rate request gets, one the client already knows.
type route struct {
	method, path string
	limit        int64
	busy         string
	agent        string // the User-Agent prefix the Worker requires there
	anonymous    bool   // no sender hash; only coarse network metadata
}

// routes is the allow-list (17 §2.2): feedback with its versioned receipt (POST sends, GET
// reads the receipt under the same Idempotency-Key), public Mod facts, suspicious-Mod
// reports, and Transport Research studies (their own agent, no forwarded address
// or address hash). Everything else is 404, like an unknown path
// at the Worker.
var routes = []route{
	{http.MethodPost, "/report/v2", 3 * 70000, "delivery_busy", "RimArcho/", false},
	{http.MethodGet, "/report/v2", 0, "delivery_busy", "RimArcho/", false},
	{http.MethodPost, "/facts", 3 * 4096, "slow_down", "RimArcho/", false},
	{http.MethodPost, "/suspect", 3 * 8192, "slow_down", "RimArcho/", false},
	{http.MethodPost, "/transport-research/v1", 3 * 1024, "slow_down", "RimArcho-Transport-Research/", true},
}

// forwardHeaders are the only request headers that reach the Worker. No address, no
// X-Forwarded-For, no cookie.
var forwardHeaders = []string{"User-Agent", "Content-Type", "Idempotency-Key"}

// replyHeaders are the only response headers passed back.
var replyHeaders = []string{"Content-Type", "Cache-Control"}

const (
	maxReply        = 64 << 10 // what RimArcho reads of a receipt
	upstreamTimeout = 6500 * time.Millisecond
	perClientWindow = 10 * time.Minute
	perClientLimit  = 30
	maxInFlight     = 64
)

type ingress struct {
	geo      *researchGeo
	upstream string // https://feedback.zixianz.com, no trailing slash
	secret   []byte // shared with the Worker (INGRESS_SECRET); empty sends no sender hash
	now      func() time.Time
	client   *http.Client
	limit    *limiter
	slots    chan struct{}
}

func newIngress(upstream string, secret []byte, client *http.Client) *ingress {
	if client == nil {
		client = &http.Client{Transport: &http.Transport{
			Proxy:               nil,
			ForceAttemptHTTP2:   true,
			MaxIdleConnsPerHost: 8,
			IdleConnTimeout:     60 * time.Second,
			TLSHandshakeTimeout: 4 * time.Second,
		}}
	}
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &ingress{upstream: strings.TrimRight(upstream, "/"), secret: secret, now: time.Now, client: &c, limit: newLimiter(time.Now),
		slots: make(chan struct{}, maxInFlight)}
}

func (g *ingress) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/health" {
		health(w, r)
		return
	}
	rt, ok := find(r.Method, r.URL.Path)
	if !ok {
		reply(w, http.StatusNotFound, "not_found")
		return
	}
	// The Worker's own check: not a defence, it keeps crawlers out (worker.mjs).
	if !strings.HasPrefix(r.Header.Get("User-Agent"), rt.agent) {
		reply(w, http.StatusForbidden, "client")
		return
	}
	if !g.limit.allow(r.RemoteAddr) {
		reply(w, http.StatusTooManyRequests, rt.busy)
		return
	}
	select {
	case g.slots <- struct{}{}:
		defer func() { <-g.slots }()
	default:
		reply(w, http.StatusTooManyRequests, rt.busy)
		return
	}
	body, ok := readBounded(r.Body, rt.limit)
	if !ok {
		reply(w, http.StatusRequestEntityTooLarge, "too_long")
		return
	}
	g.forward(w, r, rt, body)
}

func find(method, path string) (route, bool) {
	for _, rt := range routes {
		if rt.method == method && rt.path == path {
			return rt, true
		}
	}
	return route{}, false
}

// readBounded reads at most limit bytes into memory; ok is false past it.
func readBounded(body io.Reader, limit int64) ([]byte, bool) {
	if body == nil {
		return nil, true
	}
	b, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, false
	}
	return b, true
}

// forward makes one attempt: RimArcho owns every retry, and the Worker's Idempotency-Key
// receipt makes a retry through either path safe. The Worker's status and receipt come
// back unchanged; a Worker this server cannot reach is 502 with a code RimArcho reads as
// "still pending", never one it reads as final.
func (g *ingress) forward(w http.ResponseWriter, r *http.Request, rt route, body []byte) {
	ctx, cancel := context.WithTimeout(r.Context(), upstreamTimeout)
	defer cancel()
	var rd io.Reader
	if rt.method == http.MethodPost {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, rt.method, g.upstream+rt.path, rd)
	if err != nil {
		reply(w, http.StatusBadGateway, "upstream_unreachable")
		return
	}
	req.GetBody = nil
	for _, h := range forwardHeaders {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	if rt.anonymous {
		req.Header.Set("X-Rimarcho-Research-Geo", g.geo.lookup(r.RemoteAddr))
	} else {
		g.senderHeaders(req.Header, r.RemoteAddr)
	}
	res, err := g.client.Do(req)
	if err != nil {
		reply(w, http.StatusBadGateway, "upstream_unreachable")
		return
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, maxReply+1))
	if err != nil || len(out) > maxReply {
		reply(w, http.StatusBadGateway, "upstream_unreachable")
		return
	}
	for _, h := range replyHeaders {
		if v := res.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	_, _ = w.Write(out)
}

// senderHeaders lets the Worker's per-sender limits tell this server's clients apart
// (worker.mjs clientAddress): a keyed hash of the client's address and the UTC day, never
// the address, and a tag that proves it came from here. Both use the secret only the
// Worker and this server have; the hash changes every day.
func (g *ingress) senderHeaders(h http.Header, remote string) {
	if len(g.secret) == 0 {
		return
	}
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	mac := func(msg string) string {
		m := hmac.New(sha256.New, g.secret)
		m.Write([]byte(msg))
		return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
	}
	hash := mac("sender\n" + g.now().UTC().Format(time.DateOnly) + "\n" + host)
	h.Set("X-Rimarcho-Sender", hash)
	h.Set("X-Rimarcho-Ingress", mac("tag\n"+hash))
}

// health answers like the Worker's /health (same fields, same methods). country, asn and
// colo come from Cloudflare there; this server reads no location, so they are empty.
func health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		reply(w, http.StatusMethodNotAllowed, "method")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		OK      bool   `json:"ok"`
		Country string `json:"country"`
		ASN     int    `json:"asn"`
		Colo    string `json:"colo"`
	}{OK: true})
}

func reply(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// limiter counts requests per client in fixed windows. The key is a keyed hash of the
// address with a key made at start, so the map holds no address, and the whole map is
// dropped at the end of each window.
type limiter struct {
	mu     sync.Mutex
	now    func() time.Time
	key    [32]byte
	start  time.Time
	counts map[uint64]int
}

func newLimiter(now func() time.Time) *limiter {
	l := &limiter{now: now, start: now(), counts: map[uint64]int{}}
	if _, err := rand.Read(l.key[:]); err != nil {
		panic(errors.Join(errors.New("no random key"), err))
	}
	return l
}

func (l *limiter) allow(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	m := hmac.New(sha256.New, l.key[:])
	m.Write([]byte(host))
	k := binary.BigEndian.Uint64(m.Sum(nil))
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := l.now(); now.Sub(l.start) >= perClientWindow {
		l.start, l.counts = now, map[uint64]int{}
	}
	if l.counts[k] >= perClientLimit {
		return false
	}
	l.counts[k]++
	return true
}

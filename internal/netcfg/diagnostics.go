package netcfg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Only these coarse dimensions cross the wire (17 §2.2). Never pass the
// request, actual route/error strings or client identifiers to the sender.
type fallbackDiagnostic struct {
	Target        string            `json:"target"`
	Method        string            `json:"method"`
	Attempts      []fallbackAttempt `json:"attempts"`
	LanguageGroup string            `json:"lang_group,omitempty"`

	incomplete bool
}

type fallbackAttempt struct {
	Route   string `json:"route"`
	Stage   string `json:"stage"`
	Result  string `json:"result"`
	Latency string `json:"latency"`
}

func collectFallback(r *http.Request, host string) *fallbackDiagnostic {
	if !GitHubHost(host) || r.Body != nil && r.Body != http.NoBody {
		return nil
	}
	var method string
	switch r.Method {
	case "", http.MethodGet:
		method = "get"
	case http.MethodHead:
		method = "head"
	case http.MethodOptions:
		method = "options"
	default:
		return nil
	}
	return &fallbackDiagnostic{Target: githubTarget(r, host), Method: method}
}

func githubTarget(r *http.Request, host string) string {
	target := "web"
	switch host {
	case "api.github.com":
		target = "api"
	case "raw.githubusercontent.com", "gist.githubusercontent.com":
		target = "raw"
	case "codeload.github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		target = "download"
	case "github.com":
		if strings.Contains(r.URL.Path, "/releases/download/") || strings.Contains(r.URL.Path, "/archive/") {
			target = "download"
		}
	}
	return target
}

const (
	phaseDNS int32 = iota + 1
	phaseConnect
	phaseTLS
	phaseHeaders
)

// Trace hooks can run on transport goroutines; keep the furthest phase, not
// endpoints, DNS answers, certificate details or header contents.
type attemptPhase struct{ phase atomic.Int32 }

func (p *attemptPhase) advance(n int32) {
	for old := p.phase.Load(); old < n; old = p.phase.Load() {
		if p.phase.CompareAndSwap(old, n) {
			return
		}
	}
}

func (p *attemptPhase) trace(ctx context.Context) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		DNSStart:          func(httptrace.DNSStartInfo) { p.advance(phaseDNS) },
		ConnectStart:      func(string, string) { p.advance(phaseConnect) },
		TLSHandshakeStart: func() { p.advance(phaseTLS) },
		GotConn:           func(httptrace.GotConnInfo) { p.advance(phaseHeaders) },
	})
}

func (d *fallbackDiagnostic) record(rt route, p *attemptPhase, resp *http.Response, err error, elapsed time.Duration) {
	const maxAttempts = 5
	if len(d.Attempts) >= maxAttempts {
		d.incomplete = true
		return
	}
	a := fallbackAttempt{Route: "direct", Latency: latencyBand(elapsed)}
	switch rt.kind {
	case viaProxy:
		a.Route = "proxy"
		if rt.local {
			a.Route = "local-proxy"
		}
	case viaMirror:
		if rt.auto < 1 || rt.auto > len(AutoMirrorLabels) {
			d.incomplete = true
			return
		}
		a.Route = AutoMirrorLabels[rt.auto-1]
	}
	if resp != nil {
		a.Stage = "http"
		switch resp.StatusCode / 100 {
		case 2:
			a.Result = "ok"
		case 3:
			a.Result = "redirect"
		case 4:
			a.Result = "4xx"
		case 5:
			a.Result = "5xx"
		default:
			a.Result = "other-http"
		}
	} else {
		a.Stage, a.Result = attemptFailure(p.phase.Load(), err)
	}
	d.Attempts = append(d.Attempts, a)
}

func (d *fallbackDiagnostic) isFallback() bool {
	if d.incomplete || len(d.Attempts) < 2 {
		return false
	}
	for _, a := range d.Attempts[:len(d.Attempts)-1] {
		switch a.Result {
		case "error", "timeout", "5xx":
		case "4xx":
			if !strings.HasPrefix(a.Route, "mirror-") {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func attemptFailure(phase int32, err error) (stage, result string) {
	stage, result = "network", "error"
	switch phase {
	case phaseDNS:
		stage = "dns"
	case phaseConnect:
		stage = "connect"
	case phaseTLS:
		stage = "tls"
	case phaseHeaders:
		stage = "headers"
	}
	var op *net.OpError
	var dns *net.DNSError
	switch {
	case errors.As(err, &op) && (op.Op == "proxyconnect" || strings.HasPrefix(op.Op, "socks")):
		stage = "proxy"
	case errors.As(err, &dns):
		stage = "dns"
	case phase < phaseTLS && op != nil && op.Op == "dial":
		stage = "connect"
	}
	var timeout interface{ Timeout() bool }
	switch {
	case errors.Is(err, context.Canceled):
		result = "canceled"
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout():
		result = "timeout"
	}
	return stage, result
}

func latencyBand(elapsed time.Duration) string {
	switch {
	case elapsed < 250*time.Millisecond:
		return "lt250ms"
	case elapsed < time.Second:
		return "lt1s"
	case elapsed < 3*time.Second:
		return "lt3s"
	case elapsed < 10*time.Second:
		return "lt10s"
	default:
		return "gte10s"
	}
}

const fallbackIngest = "https://feedback.zixianz.com/network-fallback/v1"

var fallbackReports = struct {
	sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	sender diagnosticSender
}{sender: diagnosticSender{slots: make(chan struct{}, 2)}}

func configureDiagnostics(s *Settings) {
	fallbackReports.Lock()
	defer fallbackReports.Unlock()
	if fallbackReports.cancel != nil {
		fallbackReports.cancel()
		fallbackReports.ctx, fallbackReports.cancel = nil, nil
	}
	if s.Fallback == FallbackOn {
		fallbackReports.ctx, fallbackReports.cancel = context.WithCancel(context.Background())
	}
	resetMemory(s)
}

// Diagnostic sends use their own transport and timeout, never a GitHub mirror
// or the request chain being measured. There is no disk queue or retry.
type diagnosticSender struct {
	slots chan struct{}
	last  map[string]time.Time // category cooldown, protected by fallbackReports
}

func (s *diagnosticSender) submit(settings *Settings, d fallbackDiagnostic) {
	fallbackReports.Lock()
	defer fallbackReports.Unlock()
	ctx := fallbackReports.ctx
	if ctx == nil || cur.Load() != settings || time.Since(s.last[d.Target]) < 30*time.Second {
		return
	}
	select {
	case s.slots <- struct{}{}:
	default:
		return
	}
	if s.last == nil {
		s.last = make(map[string]time.Time)
	}
	s.last[d.Target] = time.Now()
	go func() {
		defer func() { <-s.slots }()
		t := FeedbackTCP(nil, "")
		defer t.CloseIdleConnections()
		sendDiagnostic(ctx, t, d)
	}()
}

func sendDiagnostic(ctx context.Context, transport http.RoundTripper, d fallbackDiagnostic) {
	if ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	body, err := json.Marshal(d)
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fallbackIngest, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.GetBody = nil // the report is best-effort, not a replayable POST
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "RimArcho-Fallback/1")
	resp, err := transport.RoundTrip(req) // no redirect or cookie jar
	if err == nil {
		resp.Body.Close()
	}
}

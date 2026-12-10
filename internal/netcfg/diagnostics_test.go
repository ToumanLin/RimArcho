package netcfg

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGitHubFallbackChoiceAndDiagnostics(t *testing.T) {
	var originStatus, mirrorStatus, mirrorHits atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(int(originStatus.Load()))
	}))
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mirrorHits.Add(1)
		w.WriteHeader(int(mirrorStatus.Load()))
	}))
	defer origin.Close()
	defer mirror.Close()
	was := AutoMirrors
	AutoMirrors = []string{mirror.URL}
	t.Cleanup(func() { AutoMirrors = was; Configure(Settings{}) })

	c := client(t, origin.Listener.Addr().String())
	var reports []fallbackDiagnostic
	c.Transport.(*transport).report = func(_ *Settings, d fallbackDiagnostic) {
		reports = append(reports, d)
	}
	for _, tc := range []struct {
		name, consent, mirror, method      string
		originStatus, mirrorStatus, status int
		withoutAuto                        bool
		hits, reports                      int
	}{
		{"unset preserves routing without reporting", "", "", "GET", 503, 200, 200, false, 1, 0},
		{"unknown version preserves routing without reporting", "on:9", "", "GET", 503, 200, 200, false, 1, 0},
		{"off stops automatic recovery", "off", "", "GET", 503, 200, 503, false, 0, 0},
		{"off keeps a selected mirror", "off", mirror.URL, "GET", 200, 502, 200, false, 1, 0},
		{"on with no fallback", FallbackOn, "", "GET", 200, 200, 200, false, 0, 0},
		{"client rejection is not a route failure", FallbackOn, "", "GET", 404, 200, 404, false, 0, 0},
		{"automatic recovery", FallbackOn, "", "GET", 503, 200, 200, false, 1, 1},
		{"both routes fail", FallbackOn, "", "HEAD", 503, 403, 403, false, 1, 1},
		{"never mirror trusted metadata", FallbackOn, "", "GET", 503, 200, 503, true, 0, 0},
		{"no mirror or diagnostics for writes", FallbackOn, "", "POST", 503, 200, 503, false, 0, 0},
		{"manually selected mirror is not a measured automatic route", FallbackOn, mirror.URL, "GET", 200, 502, 200, false, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			Configure(Settings{Proxy: "off", Mirror: tc.mirror, Fallback: tc.consent, LanguageGroup: "zh-Hans"})
			reports = nil
			mirrorHits.Store(0)
			originStatus.Store(int32(tc.originStatus))
			mirrorStatus.Store(int32(tc.mirrorStatus))
			req, _ := http.NewRequest(tc.method, "http://github.com/private/repo/releases/download/tag/file?secret=fixture", nil)
			if tc.withoutAuto {
				req = req.WithContext(WithoutAutoMirror(req.Context()))
			}
			req.Header.Set("Authorization", "Bearer fixture-only")
			resp, err := c.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != tc.status || int(mirrorHits.Load()) != tc.hits || len(reports) != tc.reports {
				t.Fatalf("status %d, mirror hits %d, reports %+v", resp.StatusCode, mirrorHits.Load(), reports)
			}
			if len(reports) == 0 {
				return
			}
			report := reports[0]
			end := "ok"
			if tc.mirrorStatus >= 400 {
				end = "4xx"
			}
			if report.LanguageGroup != "zh-Hans" || report.Target != "download" || report.Method != strings.ToLower(tc.method) || len(report.Attempts) != 2 ||
				report.Attempts[0].Route != "direct" || report.Attempts[0].Stage != "http" || report.Attempts[0].Result != "5xx" ||
				report.Attempts[1].Route != "mirror-1" || report.Attempts[1].Result != end {
				t.Fatalf("bad diagnostic: %+v", report)
			}
			b, _ := json.Marshal(report)
			for _, private := range []string{"private", "fixture", "github.com", "127.0.0.1", "Authorization"} {
				if strings.Contains(string(b), private) {
					t.Fatalf("serialized %q: %s", private, b)
				}
			}
			// A remembered mirror can answer as the next request's primary.
			// That is not a new failed-primary fallback.
			if tc.mirrorStatus == 200 {
				get(t, c, "GET", req.URL.String())
				if len(reports) != 1 {
					t.Fatalf("reported a remembered primary: %+v", reports)
				}
			}
		})
	}
}

func TestGitHubFallbackOffKeepsOrdinaryRouting(t *testing.T) {
	s := &Settings{Proxy: "http://127.0.0.1:1234", Fallback: "off"}
	r, _ := http.NewRequest("GET", "https://github.com/x", nil)
	routes, _ := plan(r, s)
	if len(routes) != 1 || routes[0].kind != viaProxy {
		t.Fatalf("configured proxy was not kept as the main route: %+v", routes)
	}
	r, _ = http.NewRequest("GET", "https://steamcommunity.com/x", nil)
	before, _ := plan(r, &Settings{Proxy: "off"})
	after, _ := plan(r, &Settings{Proxy: "off", Fallback: "off"})
	if !slices.Equal(before, after) {
		t.Fatalf("non-GitHub routes changed: %+v vs %+v", before, after)
	}
}

func TestFallbackAfterDNSFailureAndConsentChange(t *testing.T) {
	var revoke atomic.Bool
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if revoke.Load() {
			Configure(Settings{Proxy: "off", Fallback: "off"})
		}
		w.WriteHeader(200)
	}))
	defer mirror.Close()
	was := AutoMirrors
	AutoMirrors = []string{mirror.URL}
	t.Cleanup(func() { AutoMirrors = was; Configure(Settings{}) })

	base := http.DefaultTransport.(*http.Transport).Clone()
	dial := &net.Dialer{Timeout: time.Second}
	base.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr == "api.github.com:80" {
			return nil, &net.DNSError{Name: "not-sent.fixture", Err: "lookup failed"}
		}
		if addr != mirror.Listener.Addr().String() {
			return nil, errors.New("unexpected fixture address")
		}
		return dial.DialContext(ctx, network, addr)
	}
	tr := newTransport(base)
	var reports []fallbackDiagnostic
	tr.report = func(_ *Settings, d fallbackDiagnostic) { reports = append(reports, d) }
	c := &http.Client{Transport: tr, Timeout: time.Second}
	for _, turningOff := range []bool{false, true} {
		Configure(Settings{Proxy: "off", Fallback: FallbackOn})
		revoke.Store(turningOff)
		get(t, c, "GET", "http://api.github.com/repos/synthetic/repo")
		if len(reports) != 1 || reports[0].Target != "api" || len(reports[0].Attempts) != 2 ||
			reports[0].Attempts[0].Stage != "dns" || reports[0].Attempts[0].Result != "error" ||
			reports[0].Attempts[1].Result != "ok" {
			t.Fatalf("DNS failure or revocation was not handled: %+v", reports)
		}
	}
}

func TestFallbackDiagnosticClassifiesTypedFailures(t *testing.T) {
	for _, tc := range []struct {
		at            int32
		err           error
		stage, result string
	}{
		{0, &net.DNSError{Err: "fixture hostname"}, "dns", "error"},
		{phaseDNS, &net.DNSError{IsTimeout: true}, "dns", "timeout"},
		{0, &net.OpError{Op: "dial", Err: errors.New("fixture address")}, "connect", "error"},
		{phaseTLS, io.EOF, "tls", "error"},
		{phaseHeaders, &attemptTimeout{}, "headers", "timeout"},
		{phaseTLS, &net.OpError{Op: "proxyconnect", Err: io.EOF}, "proxy", "error"},
		{phaseConnect, context.Canceled, "connect", "canceled"},
	} {
		if stage, result := attemptFailure(tc.at, tc.err); stage != tc.stage || result != tc.result {
			t.Errorf("got %s/%s, want %s/%s", stage, result, tc.stage, tc.result)
		}
	}
	for duration, want := range map[time.Duration]string{
		0: "lt250ms", 250 * time.Millisecond: "lt1s", time.Second: "lt3s",
		3 * time.Second: "lt10s", 10 * time.Second: "gte10s",
	} {
		if got := latencyBand(duration); got != want {
			t.Errorf("bucket %s: %s", duration, got)
		}
	}
}

type diagnosticTransport func(*http.Request) (*http.Response, error)

func (f diagnosticTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFallbackDiagnosticUsesOnlyOfficialIngest(t *testing.T) {
	calls := 0
	transport := diagnosticTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		defer r.Body.Close()
		body, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || r.URL.String() != "https://feedback.zixianz.com/network-fallback/v1" ||
			r.GetBody != nil || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" ||
			r.Header.Get("User-Agent") != "RimArcho-Fallback/1" || !strings.Contains(string(body), `"target":"raw"`) {
			t.Errorf("unexpected request: %v %s", r, body)
		}
		// Even a response that wants to replay the body elsewhere is closed.
		return &http.Response{
			StatusCode: 307,
			Header:     http.Header{"Location": {"https://other.invalid/"}},
			Body:       http.NoBody,
		}, nil
	})
	Configure(Settings{Fallback: FallbackOn})
	t.Cleanup(func() { Configure(Settings{}) })
	consent := fallbackReports.ctx
	sendDiagnostic(consent, transport, fallbackDiagnostic{Target: "raw"})
	Configure(Settings{Fallback: "off"})
	sendDiagnostic(consent, transport, fallbackDiagnostic{Target: "raw"})
	if calls != 1 {
		t.Fatalf("sent %d requests (should not redirect or send after revocation)", calls)
	}
}

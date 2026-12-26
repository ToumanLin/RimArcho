package netcfg

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"testing"
)

type transferFixture func(*http.Request) (*http.Response, error)

func (f transferFixture) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestRule17TransferTrace: retry a public README once, never replay a form
// or a session, never report unknown sites (17 §2.2).
func TestRule17TransferTrace(t *testing.T) {
	for _, tc := range []struct {
		host, method, cookie  string
		status, calls, events int
	}{
		{"github.com", "GET", "", 502, 2, 1}, {"github.com", "POST", "", 502, 1, 1}, {"github.com", "GET", "x", 504, 1, 1},
		{"github.com", "GET", "", 429, 1, 1}, {"github.com.fake.invalid", "GET", "", 502, 1, 0},
	} {
		var calls int
		var events []Performance
		var progress int64
		tr := TransferTransport{Operation: "readme", Progress: func(n, total int64) { progress = n }, Emit: func(p Performance) { events = append(events, p) }, Base: transferFixture(func(r *http.Request) (*http.Response, error) {
			calls++
			if x := httptrace.ContextClientTrace(r.Context()); x != nil {
				x.DNSStart(httptrace.DNSStartInfo{})
				x.DNSDone(httptrace.DNSDoneInfo{})
				x.GotFirstResponseByte()
			}
			status := tc.status
			if calls > 1 {
				status = 200
			}
			return &http.Response{StatusCode: status, ProtoMajor: 2, ContentLength: 2, Body: io.NopCloser(strings.NewReader("ok"))}, nil
		})}
		req, _ := http.NewRequest(tc.method, "https://"+tc.host+"/README.md", nil)
		req.Header.Set("Cookie", tc.cookie)
		r, err := tr.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		io.ReadAll(r.Body)
		r.Body.Close()
		r.Body.Close()
		if calls != tc.calls || len(events) != tc.events || progress != 2 {
			t.Fatal(tc, calls, events, progress)
		}
		if calls == 2 {
			p := events[0]
			if p.Retries != "1" || p.HTTP != "h2" || p.Result != "ok" || p.DNS == "na" || p.First == "na" || p.Size != "lt64k" || p.Family != "na" {
				t.Fatal(p)
			}
		}
	}
}

// TestRule17TransferSlots: queued downloads cancel independently and leave
// metadata slots free. Do not invent missing timings (17 §2.2).
func TestRule17TransferSlots(t *testing.T) {
	tr := TransferTransport{Operation: "file", Base: transferFixture(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
	})}
	req, _ := http.NewRequest("GET", "https://github.com/a", nil)
	for range cap(fileSlots) {
		r, err := tr.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
	}
	ctx, cancel := context.WithCancel(req.Context())
	cancel()
	if _, err := tr.RoundTrip(req.WithContext(ctx)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var got Performance
	tr.Operation = "page"
	tr.Emit = func(p Performance) { got = p }
	tr.Base = transferFixture(func(r *http.Request) (*http.Response, error) {
		httptrace.ContextClientTrace(r.Context()).TLSHandshakeStart()
		return nil, errors.New("sensitive fixture")
	})
	if _, err := tr.RoundTrip(req); err == nil || got.Result != "tls" || got.First != "na" || got.HTTP != "na" {
		t.Fatal(err, got)
	}
}

// TestRule17TransferOutcomes: a challenge is not a successful page and arbitrary
// error strings must never enter a passive report (17 §2.2).
func TestRule17TransferOutcomes(t *testing.T) {
	for _, tc := range []struct {
		status               int
		header, refine, want string
	}{
		{200, "challenge", "invalid", "challenge"}, {401, "", "", "auth"}, {200, "", "invalid", "invalid"},
		{200, "", "private message", "ok"}, {403, "", "challenge", "challenge"}, {503, "", "invalid", "http"},
	} {
		req, _ := http.NewRequest("GET", "https://www.loverslab.com/", nil)
		var got []string
		tr := TransferTransport{Operation: "page", Emit: func(p Performance) { got = append(got, p.Result) }, Base: transferFixture(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tc.status, Header: http.Header{"Cf-Mitigated": {tc.header}}, Body: http.NoBody}, nil
		})}
		res, err := tr.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		TransferOutcome(res, tc.refine)
		res.Body.Close()
		res.Body.Close()
		if len(got) != 1 || got[0] != tc.want {
			t.Fatal(tc, got)
		}
	}
}

// TestRule17ExternalFileHandoff: only report a foreign HTTPS redirect as
// a handoff, never the destination or a successful download (17 §2.2).
func TestRule17ExternalFileHandoff(t *testing.T) {
	for dst, want := range map[string]string{"https://files.example.test/file?token=secret": "external", "/files/next": "redirect", "https://www.loverslab.com/login/": "redirect"} {
		var got Performance
		tr := TransferTransport{Operation: "file", Emit: func(p Performance) { got = p }, Base: transferFixture(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{dst}}, Body: http.NoBody, Request: r}, nil
		})}
		r, _ := http.NewRequest("GET", "https://www.loverslab.com/files/file/1/", nil)
		res, err := tr.RoundTrip(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got.Result != want {
			t.Fatalf("%s: got %s", want, got.Result)
		}
	}
}

// TestRule17BrowserFileTiming: no interactive wait is attributed to the
// transfer; a handoff is not a successful file download (17 §2.2).
func TestRule17BrowserFileTiming(t *testing.T) {
	b := NewBrowserFile()
	if _, ok := b.End("canceled"); ok {
		t.Fatal("prompt counted")
	}
	p, ok := b.End("external")
	if !ok || p.Result != "external" || p.Size != "na" {
		t.Fatal(p)
	}
	b = NewBrowserFile()
	b.Bytes(0)
	b.Bytes(1024)
	b.Bytes(1024)
	b.Bytes(77777)
	p, ok = b.End("ok")
	if !ok || p.Size != "lt1m" || p.Operation != "browser-file" || p.Source != "loverslab" {
		t.Fatal(p)
	}
}

// TestRule17GitGudHead: a reachability check never uses account data,
// follows a redirect or downloads an archive (17 §2.2).
func TestRule17GitGudHead(t *testing.T) {
	for code, want := range map[int]string{200: "ok", 302: "redirect", 403: "forbidden", 429: "limited", 503: "http"} {
		req, _ := http.NewRequest("HEAD", "https://gitgud.io/", nil)
		calls := 0
		p := gitGudHead(req, transferFixture(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != "HEAD" || r.URL.String() != "https://gitgud.io/" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Body != nil {
				t.Fatal("unexpected request")
			}
			return &http.Response{StatusCode: code, Header: http.Header{"Location": []string{"https://example.invalid/"}}, Body: http.NoBody}, nil
		}))
		if calls != 1 || p.Source != "gitgud" || p.Operation != "reachability" || p.Result != want || p.Size != "na" {
			t.Fatal(calls, p)
		}
	}
}

func TestNetworkBetaSteamTrace(t *testing.T) {
	for _, tc := range []struct{ url, role, connection string }{
		{"https://steamcommunity.com/sharedfiles/filedetails/changelog/12", "notes", "fresh"},
		{"https://api.steampowered.com/test", "api", "reused"},
		{"https://steamcommunity.com/workshop/", "community", "fresh"},
		{"https://community.steamstatic.com/asset", "static", "reused"},
	} {
		var got Performance
		tr := TransferTransport{Operation: "page", Emit: func(p Performance) { got = p }, Base: transferFixture(func(r *http.Request) (*http.Response, error) {
			client, server := net.Pipe()
			defer client.Close()
			defer server.Close()
			httptrace.ContextClientTrace(r.Context()).GotConn(httptrace.GotConnInfo{Conn: client, Reused: tc.connection == "reused"})
			return &http.Response{StatusCode: 200, ContentLength: 2, Body: io.NopCloser(strings.NewReader("ok"))}, nil
		})}
		req, _ := http.NewRequest("GET", tc.url, nil)
		r, err := tr.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
		if got.Role != tc.role || got.Connection != tc.connection || got.Source != "steam" {
			t.Fatal(got)
		}
	}
}

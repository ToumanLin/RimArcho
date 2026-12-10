package netcfg

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
)

// TestRule17W3AWhatMovesOn: 17 §2.2: a mirror's answer of 400 or more moves on to the next
// route, GitHub's only from 500; GET, HEAD and OPTIONS always try the next route, other
// methods only when nothing was sent (DNS, dial or proxy connect failed).
func TestRule17W3AWhatMovesOn(t *testing.T) {
	mirror, gh := route{kind: viaMirror, mirror: "https://m.example/"}, route{kind: direct}
	for _, c := range []struct {
		rt   route
		code int
		want bool
	}{{mirror, 404, true}, {mirror, 399, false}, {mirror, 502, true}, {gh, 404, false}, {gh, 500, true}} {
		if got := fallbackStatus(c.rt, c.code); got != c.want {
			t.Errorf("route %d status %d: moves on %v, want %v", c.rt.kind, c.code, got, c.want)
		}
	}
	sent := errors.New("connection reset after the request was written")
	dial := &net.OpError{Op: "dial", Err: errors.New("refused")}
	for _, c := range []struct {
		method string
		err    error
		want   bool
	}{
		{http.MethodGet, sent, true}, {http.MethodHead, sent, true}, {http.MethodOptions, sent, true}, {"", sent, true},
		{http.MethodPost, sent, false}, {http.MethodPut, sent, false},
		{http.MethodPost, dial, true}, {http.MethodPost, &net.DNSError{Err: "no such host"}, true},
	} {
		if got := retryAfter(&http.Request{Method: c.method}, c.err); got != c.want {
			t.Errorf("%q after %v: retry %v, want %v", c.method, c.err, got, c.want)
		}
	}
}

// TestRule17W3ABlockedErrorText: 17 §2.2: the failure error names the routes tried and what
// to set; a Steam host's advice starts with SteamHint; the error unwraps to its cause.
func TestRule17W3ABlockedErrorText(t *testing.T) {
	cause := errors.New("dial tcp: connection refused")
	e := &blockedError{err: cause, steam: true, tried: []string{"direct", "proxy 127.0.0.1:7890"}}
	msg := e.Error()
	if !strings.Contains(msg, "("+"tried direct, proxy 127.0.0.1:7890; "+SteamHint) {
		t.Errorf("Steam error %q: want the tried routes, then SteamHint first in the advice", msg)
	}
	if !errors.Is(e, cause) {
		t.Error("blocked error does not unwrap to its cause")
	}
	if plain := (&blockedError{err: cause}).Error(); strings.Contains(plain, SteamHint) || strings.Contains(plain, "tried ") {
		t.Errorf("non-Steam single-route error %q", plain)
	}
	// GitHub with fallback network off: the advice starts with turning it on (VM 2026-12-10).
	if gh := (&blockedError{err: cause, github: true, fallbackOff: true}).Error(); !strings.Contains(gh, "(fallback network is off: turn it on") || !strings.Contains(gh, "network.fallback on") {
		t.Errorf("GitHub error with fallback off %q", gh)
	}
	if gh := (&blockedError{err: cause, github: true}).Error(); strings.Contains(gh, "network.fallback") {
		t.Errorf("GitHub error with fallback on %q names the switch", gh)
	}
}

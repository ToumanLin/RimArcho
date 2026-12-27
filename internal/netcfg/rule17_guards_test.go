package netcfg

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// 17 §2.2: Authorization and Cookie headers are never sent to a GitHub mirror (an explicit
// one included); GitHub itself still gets them.
func TestRule17MirrorNeverGetsCredentials(t *testing.T) {
	t.Cleanup(func() { Configure(Settings{}) })
	var seen []string
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization")+"|"+r.Header.Get("Cookie"))
		io.WriteString(w, "mirror")
	}))
	t.Cleanup(mirror.Close)
	var originSeen []string
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		originSeen = append(originSeen, r.Header.Get("Authorization")+"|"+r.Header.Get("Cookie"))
		io.WriteString(w, "origin")
	}))
	t.Cleanup(origin.Close)
	c := client(t, origin.Listener.Addr().String())
	rule17Get := func() string {
		req, _ := http.NewRequest("GET", "http://github.com/ToumanLin/RimArcho/releases/download/v1/x.zip", nil)
		req.Header.Set("Authorization", "Bearer secret")
		req.Header.Set("Cookie", "session=secret")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}

	Configure(Settings{Proxy: "off", Mirror: mirror.URL})
	if got := rule17Get(); got != "mirror" || len(seen) != 1 || seen[0] != "|" {
		t.Fatalf("mirror answered %q and saw credentials %q", got, seen)
	}
	Configure(Settings{Proxy: "off", Mirror: "off"})
	if got := rule17Get(); got != "origin" || len(originSeen) != 1 || originSeen[0] != "Bearer secret|session=secret" {
		t.Fatalf("GitHub answered %q and saw %q; it keeps the caller's headers", got, originSeen)
	}
}

// 17 §2.2: the fallback's numbers. Each route gets 10 s to answer with headers, no route
// starts after 30 s, the last gets at least 5 s (so a blocked request fails within about
// 35 s, near the plain client's 30 s dial timeout); the route that answered is remembered
// for 10 minutes (automatic download mirrors: TestRule17DownloadMirrorHealth); a system
// proxy whose port refuses is skipped for one minute. The local
// proxy probe dials only these loopback ports: Clash mixed 7890, Clash Verge Rev 7897,
// v2rayN HTTP 10809 and SOCKS 10808. The automatic mirrors are three operators, in this
// order, checked before each release (fetch a release asset through each, compare SHA-256)
// and changed only in code, never from community data. Each slot reports under its own
// diagnostic label; a replaced operator's label is never reused.
func TestRule17FallbackLimitsAndLists(t *testing.T) {
	if AttemptLimit != 10*time.Second || ChainLimit != 30*time.Second || MinAttempt != 5*time.Second {
		t.Errorf("limits %v / %v / %v, want 10s / 30s / 5s", AttemptLimit, ChainLimit, MinAttempt)
	}
	if RememberFor != 10*time.Minute || DeadFor != time.Minute || probeTimeout != 300*time.Millisecond {
		t.Errorf("memory %v, dead proxy %v, probe %v; want 10m, 1m, 300ms", RememberFor, DeadFor, probeTimeout)
	}
	if want := []string{"http://127.0.0.1:7890", "http://127.0.0.1:7897", "http://127.0.0.1:10809", "socks5://127.0.0.1:10808"}; !slices.Equal(LocalProxyPorts, want) {
		t.Errorf("LocalProxyPorts %v, want %v", LocalProxyPorts, want)
	}
	if want := []string{"https://gh-proxy.com/", "https://gh.monlor.com/", "https://ghm.078465.xyz/"}; !slices.Equal(AutoMirrors, want) {
		t.Errorf("AutoMirrors %v, want %v: check each new mirror serves a release asset byte-identical to GitHub's, then update this test", AutoMirrors, want)
	}
	// A diagnostic label names one operator for good: a new operator gets a label never used
	// before, and the collector must accept it (feedback-relay/network-fallback.mjs).
	if want := []string{"mirror-1", "mirror-4", "mirror-5"}; !slices.Equal(AutoMirrorLabels, want) {
		t.Errorf("AutoMirrorLabels %v, want %v: a replaced mirror takes a new label (mirror-2 ghfast.top and mirror-3 ghproxy.net are retired)", AutoMirrorLabels, want)
	}
	for _, h := range []string{"github.com", "api.github.com", "codeload.github.com", "raw.githubusercontent.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com", "gist.githubusercontent.com", "GitHub.com"} {
		if !GitHubHost(h) {
			t.Errorf("%s is a GitHub host mirrors serve", h)
		}
	}
	if GitHubHost("example.githubusercontent.com") || GitHubHost("gitlab.com") {
		t.Error("only the listed GitHub hosts go through a mirror")
	}
	for _, h := range []string{"steamcommunity.com", "api.steampowered.com", "cdn.steamstatic.com", "x.steamcontent.com", "images.steamusercontent.com", "cm.steamserver.net", "steamgames.com", "steamcdn-a.akamaihd.net"} {
		if !SteamHost(h) {
			t.Errorf("%s is a Steam host (direct first)", h)
		}
	}
}

// 17 §2.2: a proxy on this machine goes ahead of the public GitHub mirrors (in the 12-07..12-14
// diagnostics a found local proxy answered 73%, the spare mirrors 6-16%), and an automatic
// mirror after the first gets SpareMirrorLimit, 5 s, instead of AttemptLimit: the spare
// mirrors' answers came within 3 s, their failures were 5-10 s timeouts. The first
// automatic mirror, a mirror the player set and every other route keep AttemptLimit.
func TestRule17LocalProxyBeforeSpareMirrors(t *testing.T) {
	setup(t, "http://mirror-a.test/", "http://mirror-b.test/", "http://mirror-c.test/")
	if SpareMirrorLimit != 5*time.Second {
		t.Errorf("SpareMirrorLimit %v, want 5s", SpareMirrorLimit)
	}
	kinds := func(s Settings) []string {
		req, _ := http.NewRequest("GET", "https://github.com/o/r/releases/download/v1/x.zip", nil)
		routes, _ := plan(req, &s)
		var out []string
		for _, rt := range routes {
			switch rt.kind {
			case viaLocal:
				out = append(out, "local")
			case viaProxy:
				out = append(out, "proxy")
			case viaMirror:
				out = append(out, fmt.Sprint("mirror-", rt.auto))
			default:
				out = append(out, "direct")
			}
		}
		return out
	}
	// No system proxy: the loopback probe comes right after GitHub, before any mirror.
	if got := kinds(Settings{}); !slices.Equal(got, []string{"direct", "local", "mirror-1", "mirror-2", "mirror-3"}) {
		t.Errorf("no proxy: %v", got)
	}
	// A system proxy (Clash's own, on loopback) and a set proxy go first, mirrors last.
	readSystem = func() systemProxySettings { return systemProxySettings{Enabled: true, Server: "127.0.0.1:7890"} }
	sysCache.at = time.Time{}
	if got := kinds(Settings{}); !slices.Equal(got, []string{"proxy", "direct", "mirror-1", "mirror-2", "mirror-3"}) {
		t.Errorf("system proxy: %v", got)
	}
	if got := kinds(Settings{Proxy: "http://127.0.0.1:7897"}); !slices.Equal(got, []string{"proxy", "mirror-1", "mirror-2", "mirror-3"}) {
		t.Errorf("set proxy: %v", got)
	}

	req, _ := http.NewRequest("GET", "https://github.com/x", nil)
	start := time.Now()
	for _, c := range []struct {
		rt   route
		want time.Duration
	}{
		{route{kind: direct}, AttemptLimit},
		{route{kind: viaLocal}, AttemptLimit},
		{route{kind: viaMirror, auto: 1}, AttemptLimit},
		{route{kind: viaMirror, auto: 2}, SpareMirrorLimit},
		{route{kind: viaMirror, auto: 3}, SpareMirrorLimit},
		{route{kind: viaMirror}, AttemptLimit}, // a mirror the player set
	} {
		if got, ok := attemptLimit(req, c.rt, 1, false, errors.New("failed"), start); !ok || got != c.want {
			t.Errorf("%+v: limit %v, want %v", c.rt, got, c.want)
		}
	}
}

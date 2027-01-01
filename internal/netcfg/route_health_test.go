package netcfg

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// TestRule17RouteHealth: 17 §2.2. Two consecutive misses within two
// minutes suppress a preference for two minutes, without sliding expiry.
// A response restores transport health, and a win restores mirror health.
func TestRule17RouteHealth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		old := cur.Load()
		s := &Settings{Proxy: "off"}
		resetMemory(s)
		defer resetMemory(old)
		const host = "github.com"
		proxy := route{kind: viaProxy, local: true, proxy: &url.URL{Host: "127.0.0.1:7890"}}
		mirror := route{kind: viaMirror, auto: 1, mirror: "https://one.test/"}
		for _, rt := range []route{proxy, mirror} {
			resetMemory(s)
			check := func(want string) {
				t.Helper()
				if got := preferredRoute(host, []route{{}, rt}, false, time.Now()); got != want {
					t.Fatalf("%s preference %q want %q", rt, got, want)
				}
			}
			win := func() { recordRoute(s, host, rt, false, true, nil) }
			miss := func() { recordRoute(s, host, rt, false, false, nil) }
			win()
			miss()
			check(rt.key())
			time.Sleep(2 * time.Minute)
			miss()
			check(rt.key())
			win()
			miss()
			check(rt.key())
			miss()
			check("")
			time.Sleep(time.Minute)
			miss()
			check("")
			time.Sleep(time.Minute)
			check(rt.key())
			miss()
			miss()
			check("")
			win()
			check(rt.key())
		}
	})
}

// TestRule17PassiveMirrorOrder: 17 §2.2. Observe only existing attempts;
// ordinary mirrors cool per host, independently of shared download slots.
func TestRule17PassiveMirrorOrder(t *testing.T) {
	a := newCounter(t, 429, "limited")
	b := newCounter(t, 404, "missing")
	setup(t, a.URL, b.URL)
	Configure(Settings{Proxy: "off"})
	client := routed(t, map[string]string{"github.com": "refuse"})
	const web = "http://github.com/o/r"
	check := func(target string, want ...int) {
		t.Helper()
		req, _ := http.NewRequest("GET", target, nil)
		routes, _ := plan(req, cur.Load())
		if got := routeSlots(routes); !slices.Equal(got, want) {
			t.Fatalf("%s order %v want %v", target, got, want)
		}
	}
	for i := 1; i <= 2; i++ {
		if got, err := body(t, client, "GET", web); err != nil || got != "missing" || a.n() != i || b.n() != i {
			t.Fatalf("attempt %d: %q %v hits %d/%d", i, got, err, a.n(), b.n())
		}
		if i == 1 {
			check(web, 0, 1, 2)
		}
	}
	check(web, 0, 2, 1)
	check(assetURL, 0, 1, 2)
	check("https://api.github.com/repos/o/r", 0, 1, 2)
	if got, err := body(t, client, "GET", web); err != nil || got != "limited" || a.n() != 3 || b.n() != 3 {
		t.Fatalf("cooled route not retained: %q %v", got, err)
	}
	networkChanged()
	check(web, 0, 1, 2)
}

// TestRule17HealthGeneration: 17 §2.2. Neither old wins nor late
// refusals can overwrite the new network's route and proxy state.
func TestRule17HealthGeneration(t *testing.T) {
	old := cur.Load()
	defer resetMemory(old)
	s := &Settings{Proxy: "off"}
	resetMemory(s)
	const host = "github.com"
	m := route{kind: viaMirror, auto: 1, mirror: "https://one.test/"}
	p := &url.URL{Host: "127.0.0.1:7890"}
	recordRoute(s, host, m, true, true, nil)
	markDead(s, p)
	networkChanged()
	mem.Lock()
	mem.local = p
	mem.Unlock()
	for range 2 {
		recordRoute(s, host, m, true, false, nil)
		recordRoute(s, host, m, false, true, nil)
	}
	markDead(s, p)
	forgetLocal(s)
	used(s, host, m, true, nil)
	if _, ok := LastUsed(true); ok || proxyDead(p) || mem.local != p || len(mem.mirrors) != 0 || len(mem.hosts) != 0 {
		t.Fatal("retired route state crossed network boundary")
	}
}

// TestRule17DownloadCooldown: 17 §2.2. A second download failure
// ranks behind even a single miss across hosts. Success restores the
// slot without promoting it over another host's origin.
func TestRule17DownloadCooldown(t *testing.T) {
	old := cur.Load()
	defer resetMemory(old)
	s := &Settings{Proxy: "off"}
	resetMemory(s)
	const host = "github.com"
	a := route{kind: viaMirror, auto: 1, mirror: "https://one.test/"}
	b := route{kind: viaMirror, auto: 2, mirror: "https://two.test/"}
	check := func(want ...int) {
		t.Helper()
		routes := []route{{}, a, b}
		k := preferredRoute("codeload.github.com", routes, true, time.Now())
		if k != "" || !slices.Equal(routeSlots(routes), want) {
			t.Fatalf("preference %q order %v want %v", k, routeSlots(routes), want)
		}
	}
	recordRoute(s, host, a, true, false, nil)
	recordRoute(s, host, b, true, false, nil)
	check(0, 1, 2)
	recordRoute(s, host, a, true, false, &http.Response{StatusCode: 503})
	check(0, 2, 1)
	recordRoute(s, host, a, true, true, nil)
	check(0, 1, 2)
}

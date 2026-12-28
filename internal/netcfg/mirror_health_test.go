package netcfg

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

const assetURL = "http://github.com/o/r/releases/download/v1/file.zip"

func routeSlots(routes []route) []int {
	var got []int
	for _, rt := range routes {
		got = append(got, rt.auto)
	}
	return got
}

// 17 ?2.2: only automatic downloads share mirror health. Failed slots
// stay available last, successful slots move up, and cold order returns
// after two minutes. The origin stays first on a different host.
func TestRule17DownloadMirrorHealth(t *testing.T) {
	bad := newCounter(t, 503, "down")
	missing := newCounter(t, 404, "missing")
	good := newCounter(t, 200, "ok")
	setup(t, bad.URL, missing.URL, good.URL)
	Configure(Settings{Proxy: "off"})
	req, _ := http.NewRequest("GET", assetURL, nil)
	cold, _ := plan(req, cur.Load())
	c := routed(t, map[string]string{"github.com": "refuse"})
	if got, err := body(t, c, "GET", assetURL); err != nil || got != "ok" {
		t.Fatalf("download: %q %v", got, err)
	}
	check := func(r *http.Request, want ...int) {
		t.Helper()
		routes, _ := plan(r, cur.Load())
		if got := routeSlots(routes); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", r.URL.Host, got, want)
		}
	}
	check(req, 3, 0, 2, 1)
	archive, _ := http.NewRequest("HEAD", "https://codeload.github.com/o/r/zip/main", nil)
	check(archive, 0, 3, 2, 1)
	web, _ := http.NewRequest("GET", "https://github.com/o/r", nil)
	check(web, 0, 1, 2, 3)
	check(req.WithContext(WithoutAutoMirror(req.Context())), 0)
	post, _ := http.NewRequest("POST", assetURL, nil)
	check(post, 0)
	if key := preferredRoute("github.com", cold, true, time.Now().Add(2*time.Minute)); key != "" ||
		!slices.Equal(routeSlots(cold), []int{0, 1, 2, 3}) {
		t.Errorf("expired: %q %v", key, routeSlots(cold))
	}
	Configure(Settings{Proxy: "off"})
	check(req, 0, 1, 2, 3)
}

// 17 ?2.2: a final HTTP failure still reaches the caller but never
// promotes a mirror. Transport failures also cool a slot, not remove it.
func TestRule17DownloadMirrorFailures(t *testing.T) {
	bad := newCounter(t, 502, "down")
	missing := newCounter(t, 404, "missing")
	setup(t, "http://broken.test/", missing.URL, bad.URL)
	Configure(Settings{Proxy: "off"})
	c := routed(t, map[string]string{"github.com": "refuse", "broken.test": "refuse"})
	if got, err := body(t, c, "GET", assetURL); err != nil || got != "down" {
		t.Fatalf("final response: %q %v", got, err)
	}
	req, _ := http.NewRequest("GET", assetURL, nil)
	routes, _ := plan(req, cur.Load())
	if got := routeSlots(routes); !slices.Equal(got, []int{0, 2, 1, 3}) {
		t.Fatalf("after failures: %v", got)
	}
}

// 17 ?2.2: even with a warm mirror a selected proxy goes first and
// carries every attempt; a trusted request never takes the mirror.
func TestRule17DownloadMirrorExplicitProxy(t *testing.T) {
	proxy := newCounter(t, 503, "proxy")
	setup(t, "http://one.test/", "http://two.test/")
	Configure(Settings{Proxy: proxy.URL})
	req, _ := http.NewRequest("GET", assetURL, nil)
	routes, _ := plan(req, cur.Load())
	recordRoute(cur.Load(), "github.com", routes[2], true, true, &http.Response{StatusCode: 200})
	routes, _ = plan(req, cur.Load())
	if routes[0].kind != viaProxy || !slices.Equal(routeSlots(routes), []int{0, 2, 1}) {
		t.Fatalf("warm proxy order: %+v", routes)
	}
	for _, rt := range routes {
		if rt.proxy == nil || rt.proxy.String() != proxy.URL {
			t.Fatalf("lost proxy on %v", rt)
		}
	}
	c := routed(t, nil)
	resp, err := c.Do(req.WithContext(WithoutAutoMirror(context.Background())))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if proxy.n() != 1 || proxy.hits[0] != "GET "+assetURL {
		t.Fatalf("trusted request: %v", proxy.hits)
	}
}

// 17 ?2.2: concurrent downloads share route health, but even reapplying
// identical settings retires all in-flight observations.
func TestRule17DownloadMirrorConcurrentReset(t *testing.T) {
	// Raw HTTP requests share the scheduler's metadata lane. Expect one
	// full lane in flight; queued work would belong to the new settings.
	entered := make(chan struct{}, metadataLimit)
	release := make(chan struct{})
	m := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
		w.WriteHeader(http.StatusOK)
	}))
	defer m.Close()
	var wg sync.WaitGroup
	defer wg.Wait()
	defer close(release)
	setup(t, m.URL)
	s := Settings{Proxy: "off"}
	Configure(s)
	c := routed(t, map[string]string{"github.com": "refuse"})
	for range cap(entered) {
		wg.Go(func() {
			if _, err := body(t, c, "GET", assetURL); err != nil {
				t.Errorf("download: %v", err)
			}
		})
	}
	deadline := time.After(5 * time.Second)
	for range cap(entered) {
		select {
		case <-entered:
		case <-deadline:
			t.Fatal("downloads did not reach the mirror")
		}
	}
	Configure(s)
	for range cap(entered) {
		release <- struct{}{}
	}
	wg.Wait()
	req, _ := http.NewRequest("GET", assetURL, nil)
	routes, _ := plan(req, cur.Load())
	if routes[0].kind != direct {
		t.Fatalf("retired mirror won: %v", routes)
	}
}

// 17 ?2.2: a once healthy mirror that starts rate limiting loses priority.
// Its replacement keeps its diagnostic slot, and no credentials follow it.
func TestRule17DownloadMirrorRecovery(t *testing.T) {
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("credentials reached the mirror")
		}
		if r.Method == "GET" {
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}))
	defer first.Close()
	second := newCounter(t, 200, "recovered")
	setup(t, first.URL, second.URL)
	Configure(Settings{Proxy: "off", Fallback: FallbackOn})
	c := routed(t, map[string]string{"github.com": "refuse"})
	var last fallbackDiagnostic
	c.Transport.(*transport).report = func(_ *Settings, d fallbackDiagnostic) { last = d }
	if _, err := body(t, c, "HEAD", assetURL); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("GET", assetURL, nil)
	req.Header.Set("Authorization", "Bearer fixture")
	req.Header.Set("Cookie", "session=fixture")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(last.Attempts) != 3 || last.Attempts[0].Route != "mirror-1" ||
		last.Attempts[1].Route != "direct" || last.Attempts[2].Route != "mirror-4" {
		t.Fatalf("recovery: %+v", last)
	}
	routes, _ := plan(req, cur.Load())
	if got := routeSlots(routes); !slices.Equal(got, []int{2, 0, 1}) {
		t.Fatalf("new winner: %v", got)
	}
}

package netcfg

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"sync/atomic"
	"testing"
	"time"
)

// TestRule17NetworkPool: 17 §2.2. Retire connection and route state at
// network boundaries. Do not interrupt an already admitted response.
func TestRule17NetworkPool(t *testing.T) {
	old := cur.Load()
	resetMemory(&Settings{Proxy: "off"})
	defer resetMemory(old)
	var connections atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		io.WriteString(w, "test")
	}))
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			connections.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()
	p := NewPool(FeedbackTCP(nil, ""))
	defer p.CloseIdleConnections()
	client := &http.Client{Transport: p, Timeout: 5 * time.Second}
	get := func() *http.Response {
		t.Helper()
		r, e := client.Get(srv.URL)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	check := func(r *http.Response) {
		t.Helper()
		b, e := io.ReadAll(r.Body)
		r.Body.Close()
		if e != nil || string(b) != "test" {
			t.Fatal(string(b), e)
		}
	}
	check(get())
	check(get())
	if connections.Load() != 1 {
		t.Fatal("not reusing")
	}
	before := cur.Load()
	recordRoute(before, "example.org", route{}, false, true, nil)
	active := get()
	var state networkSnapshot
	now := time.Now()
	state.refresh(now, func() (uint64, error) { return 1, nil })
	state.refresh(now.Add(time.Second), func() (uint64, error) { panic("frequent sampling") })
	state.refresh(now.Add(time.Minute), func() (uint64, error) { return 0, errors.New("temporary enumeration failure") })
	state.refresh(now.Add(2*time.Minute), func() (uint64, error) { return 1, nil })
	if before != cur.Load() {
		t.Fatal("unchanged or unreadable interfaces discarded the pool")
	}
	state.refresh(now.Add(3*time.Minute), func() (uint64, error) { return 2, nil })
	check(active)
	recordRoute(before, "stale.example", route{}, false, true, nil)
	if current().Proxy != "off" || len(mem.hosts) != 0 || before == cur.Load() {
		t.Fatal("route reset failed")
	}
	check(get())
	check(get())
	if connections.Load() != 2 {
		t.Fatal("old connection reused or pool never warmed", connections.Load())
	}
	Configure(Settings{Proxy: "system"})
	check(get())
	if connections.Load() != 3 {
		t.Fatal("proxy change reused old socket")
	}
}

// TestRule17BurstPool: 17 §2.2. A second burst can reuse the connections
// admitted for the first burst, but never after a network change.
func TestRule17BurstPool(t *testing.T) {
	old := cur.Load()
	defer resetMemory(old)
	resetMemory(&Settings{Proxy: "off"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "test") }))
	defer srv.Close()
	tr := newTransport(&http.Transport{})
	defer tr.base.CloseIdleConnections()
	c := &http.Client{Transport: tr}
	burst := func() int {
		var bodies []io.ReadCloser
		reused := 0
		for range metadataLimit {
			req, _ := http.NewRequestWithContext(t.Context(), "GET", srv.URL, nil)
			trace := &httptrace.ClientTrace{GotConn: func(i httptrace.GotConnInfo) {
				if i.Reused {
					reused++
				}
			}}
			res, err := c.Do(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
			if err != nil {
				t.Fatal(err)
			}
			bodies = append(bodies, res.Body)
		}
		for _, b := range bodies {
			_, err := io.Copy(io.Discard, b)
			b.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		return reused
	}
	if burst() != 0 || burst() != metadataLimit {
		t.Fatal("missed reuse")
	}
	before := NetworkGeneration()
	networkChanged()
	if before == NetworkGeneration() || burst() != 0 {
		t.Fatal("stale network generation")
	}
}

package app

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// TestRule17UpdatePools: unattended tasks reuse proxy-aware connections
// without sharing mutable release clients or public mirror routes (17 §2.2).
func TestRule17UpdatePools(t *testing.T) {
	a := new(App)
	first, next := a.betaClient(), a.betaClient()
	first.NetworkBeta = true
	if next.NetworkBeta || first.HTTP == next.HTTP || first.HTTP.Transport != next.HTTP.Transport {
		t.Fatal("beta tasks must share only the transport")
	}
	if first.HTTP.Transport != betaPool || betaPool == signedPool ||
		betaTransport.Proxy == nil || signedTransport.Proxy == nil ||
		betaPool == a.downloadTransport() || signedPool == a.downloadTransport() {
		t.Fatal("unattended transport isolation lost")
	}
	if next.Steady == nil {
		t.Fatal("missing archive recovery")
	}
	if betaTransport.ResponseHeaderTimeout != 30*time.Second || next.HTTP.Jar != nil {
		t.Fatal("beta request policy changed")
	}
}

// TestRule17DownloadPool: detached Git and resource tasks reuse the same
// routed connection, never a caller's session or another pool (17 §2.2).
func TestRule17DownloadPool(t *testing.T) {
	const sha = "0123456789012345678901234567890123456789"
	var connections atomic.Int32
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("session leaked into public request")
		}
		if r.URL.Path == "/repo/info/refs" {
			w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
			ref := sha + " refs/heads/main\x00multi_ack\n"
			fmt.Fprintf(w, "001e# service=git-upload-pack\n0000%04x%s0000", len(ref)+4, ref)
			return
		}
		fmt.Fprint(w, "resource")
	}))
	s.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	s.StartTLS()
	defer s.Close()
	u, _ := url.Parse(s.URL)
	jar, _ := cookiejar.New(nil)
	jar.SetCookies(u, []*http.Cookie{{Name: "session", Value: "private"}})
	for i := int32(1); i <= 2; i++ {
		pool := s.Client().Transport.(*http.Transport).Clone()
		defer pool.CloseIdleConnections()
		base := operationFixture(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/repo/info/refs" && netcfg.AutoMirrorAllowed(r.Context()) {
				t.Error("Git negotiation allowed automatic mirror")
			}
			return pool.RoundTrip(r)
		})
		root := &App{HTTP: &http.Client{Transport: base, Jar: jar, Timeout: time.Minute}}
		for _, op := range []string{"page", "refs", "file", "refs", "archive"} {
			task := new(App)
			task.ReadOptions(root)
			if op == "refs" {
				got, err := task.remoteCommit(context.Background(), s.URL+"/repo", "branch", "main")
				if err != nil || got != sha {
					t.Fatalf("Git refs: %q, %v", got, err)
				}
				continue
			}
			c := task.OperationClient(op)
			resp, err := c.Get(s.URL + "/" + op)
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil || string(b) != "resource" {
				t.Fatalf("%s: %q, %v", op, b, err)
			}
		}
		if connections.Load() != i || root.HTTP.Jar != jar || root.HTTP.Timeout != time.Minute {
			t.Fatalf("pool %d: %d connections or shared client mutated", i, connections.Load())
		}
	}
}

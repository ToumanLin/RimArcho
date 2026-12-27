package app

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// TestRule08DataStopsAtUnreachable: every source has to succeed (08 §2.3 D2), so after one
// that does not answer or stands still the others are not tried, and the player waits once,
// not once for each. The failure says what happened (17 §2.2).
func TestRule08DataStopsAtUnreachable(t *testing.T) {
	old := downloadWindow
	downloadWindow = 50 * time.Millisecond
	defer func() { downloadWindow = old }()
	home := t.TempDir()
	st, err := store.Open(filepath.Join(home, "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a := &App{Home: home, Store: st, Now: time.Now}

	var hits atomic.Int32
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte(`{"timestamp":1,`))
		w.(http.Flusher).Flush()
		<-done
	}))
	defer srv.Close()
	defer close(done)
	set := func(url string) {
		for _, d := range Datasets {
			if err := st.SetMeta("cfg:data."+d.Key+".url", url); err != nil {
				t.Fatal(err)
			}
		}
	}
	check := func(why string) {
		t.Helper()
		res, err := a.UpdateData(nil, false)
		if err == nil || err.Error() != why {
			t.Fatalf("got %v, want %q", err, why)
		}
		if len(res) != len(Datasets) || res[0].Err == nil {
			t.Fatalf("results: %+v", res)
		}
		for _, u := range res[1:] {
			if u.Err != nil {
				t.Errorf("%s was tried: %v", u.Dataset.Key, u.Err)
			}
		}
	}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer slow.Close()
	if err := st.SetMeta("cfg:network.fallback", "off"); err != nil {
		t.Fatal(err)
	}
	if !a.githubDataWait(&unreachableError{"https://raw.githubusercontent.com/o/r/main/data", netcfg.ErrStalled}) || a.githubDataWait(&unreachableError{slow.URL, netcfg.ErrStalled}) {
		t.Fatal("fallback hint for wrong host")
	}
	oldHeader := dataHeaderWait
	defer func() { dataHeaderWait = oldHeader }()
	dataHeaderWait = 25 * time.Millisecond
	set(slow.URL)
	check(DataStalled)
	dataHeaderWait = oldHeader
	set(srv.URL)
	check(DataStalled)
	if hits.Load() != 1 {
		t.Errorf("%d requests, want 1", hits.Load())
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := "http://" + l.Addr().String()
	l.Close()
	set(closed)
	check(DataDownloadFailed)

	// SteamCMD's and todds' downloads use the same watch
	resp, err := a.steadyGet(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if _, err := readToolDownload(resp, nil); !errors.Is(err, netcfg.ErrStalled) {
		t.Errorf("tool download: %v", err)
	}
	if !strings.Contains((&unreachableError{closed, netcfg.ErrStalled}).Error(), closed) {
		t.Error("the raw error does not name the source")
	}
}

// TestRule17OwnUpdateStalls: RimArcho's own update and Archo Agent's come through a client
// that ends a download standing still, so the next source is tried (17 §2.2, §5.1).
func TestRule17OwnUpdateStalls(t *testing.T) {
	old := downloadWindow
	downloadWindow = 50 * time.Millisecond
	defer func() { downloadWindow = old }()
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("start"))
		w.(http.Flusher).Flush()
		<-done
	}))
	defer srv.Close()
	defer close(done)
	a := &App{HTTP: srv.Client()}
	for name, c := range map[string]*selfupdate.Client{"RimArcho": a.selfClient(), "Archo Agent": a.agentClient()} {
		if c.Steady == nil {
			t.Errorf("%s: no watch", name)
			continue
		}
		req, _ := http.NewRequest("GET", srv.URL, nil)
		resp, err := c.Steady(srv.Client(), req)
		if err == nil {
			_, err = io.ReadAll(resp.Body)
			resp.Body.Close()
		}
		if !errors.Is(err, netcfg.ErrStalled) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

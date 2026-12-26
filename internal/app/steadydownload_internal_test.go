package app

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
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

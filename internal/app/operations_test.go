package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/store"
)

type operationFixture func(*http.Request) (*http.Response, error)

func (f operationFixture) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestRule17ReadmeCache: concurrent previews share a fill, hits do not fetch,
// validators refresh the same ref and transport failures can reuse the last
// complete public text, never a different commit or a canceled call (17 §2.2).
func TestRule17ReadmeCache(t *testing.T) {
	var count atomic.Int32
	var offline atomic.Bool
	a := &App{Home: t.TempDir()}
	a.HTTP = &http.Client{Transport: operationFixture(func(r *http.Request) (*http.Response, error) {
		count.Add(1)
		if offline.Load() {
			return nil, errors.New("offline")
		}
		status := 200
		if r.Header.Get("If-None-Match") == "rev" {
			status = 304
		}
		return &http.Response{Header: http.Header{"Etag": {"rev"}}, StatusCode: status, Body: io.NopCloser(strings.NewReader("preview"))}, nil
	})}
	c := a.OperationClient("readme")
	url := "https://raw.githubusercontent.com/test/repo/abc/README.md"
	read := func() {
		r, err := c.Get(url)
		if err != nil {
			t.Error(err)
			return
		}
		defer r.Body.Close()
		b, err := io.ReadAll(r.Body)
		if err != nil || string(b) != "preview" {
			t.Error(string(b), err)
		}
	}
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() { defer wg.Done(); read() }()
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatal(count.Load())
	}
	matches, _ := filepath.Glob(filepath.Join(a.cacheDir("network-readme"), "*.json"))
	if len(matches) != 1 {
		t.Fatal(matches)
	}
	expire := func() { writeReadme(matches[0], readmeEntry{Body: []byte("preview"), ETag: "rev"}) }
	expire()
	read()
	read()
	if count.Load() != 2 {
		t.Fatal(count.Load())
	}
	expire()
	offline.Store(true)
	read()
	if _, err := c.Get(strings.Replace(url, "abc", "other", 1)); err == nil {
		t.Fatal("reused different commit")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	if _, err := c.Do(req); err == nil {
		t.Fatal("stale returned on cancel")
	}
}
func TestNetworkImageEviction(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"keep.png", "aaaaaaaaaaaaaaaaaaaa.png", "bbbbbbbbbbbbbbbbbbbb.png"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("abc"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	trimMedia(dir, ".png", filepath.Join(dir, "bbbbbbbbbbbbbbbbbbbb.png"), 3)
	if entries, _ := os.ReadDir(dir); len(entries) != 2 || entries[0].Name() != "bbbbbbbbbbbbbbbbbbbb.png" {
		t.Fatal(entries)
	}
}

// TestRule17PassiveBudget: no observations without research (a switch turned on before the
// samples existed counts: the player's decision, 2026-12-17), at most six per UTC
// day and a minute apart. Turning off also cancels a pending post (17 §2.2).
func TestRule17PassiveBudget(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	a := &App{Store: db, SelfVersion: "1.2.0", Now: func() time.Time { return now }}
	var calls int
	send := func(context.Context, netcfg.Performance) error { calls++; return nil }
	p := netcfg.Performance{}
	if err := db.SetMeta("cfg:network.research", "off"); err != nil {
		t.Fatal(err)
	}
	a.sendOperation(p, send)
	if calls != 0 || a.operationObserver() != nil {
		t.Fatal("sent with research off")
	}
	if err := db.SetMeta("cfg:network.research", ResearchOn); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		a.sendOperation(p, send)
		a.sendOperation(p, send)
		now = now.Add(time.Minute)
	}
	if calls != 6 {
		t.Fatal(calls)
	}
	now = now.Add(24 * time.Hour)
	a.sendOperation(p, func(ctx context.Context, _ netcfg.Performance) error {
		calls++
		if err := db.SetMeta("cfg:network.research", "off"); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("upload still active")
		}
		return nil
	})
	if calls != 7 {
		t.Fatal(calls)
	}
}

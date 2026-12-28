//go:build windows || cgo

package gui

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 17 §2.2: a burst of speculative image requests leaves room for the image
// the player is looking at. Exercise the page through the real scheduler.
func TestRule164ImageVisibleBeforePrefetch(t *testing.T) {
	e, api, _ := fixture(t)
	h := handler(api, fstest.MapFS{})
	synctest.Test(t, func(t *testing.T) {
		hold := make(chan struct{})
		defer close(hold)
		visible := make(chan struct{})
		e.App.HTTP = &http.Client{Transport: accountTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/visible" {
				close(visible)
			} else {
				<-hold
			}
			return &http.Response{StatusCode: 404, Body: http.NoBody}, nil
		})}
		start := func(name string, prefetch bool) {
			r := httptest.NewRequest("GET", "/img?u=https://images.steamusercontent.com/"+name, nil)
			if prefetch {
				r.Header.Set("Sec-Purpose", "prefetch")
			}
			go h.ServeHTTP(httptest.NewRecorder(), r)
		}
		for i := range 10 {
			start(fmt.Sprint(i), true)
		}
		synctest.Wait()
		start("visible", false)
		synctest.Wait()
		select {
		case <-visible:
		default:
			t.Error("visible preview queued behind prefetch")
		}
	})
}

// 16 §4.4: the page serves an already downloaded preview or embedded image
// offline. The WebView must not persist the original URL as a cache key.
func TestRule164ImageHandlerOffline(t *testing.T) {
	e, api, _ := fixture(t)
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 60, 24))); err != nil {
		t.Fatal(err)
	}
	calls := 0
	e.App.HTTP = &http.Client{Transport: accountTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(pic.Bytes()))}, nil
	})}
	h := handler(api, fstest.MapFS{})
	get := func(raw string, status int) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/img?u="+url.QueryEscape(raw), nil))
		if rec.Code != status || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("image: HTTP %d, headers %v", rec.Code, rec.Header())
		}
		if status == 200 {
			if cfg, err := png.DecodeConfig(rec.Body); err != nil || cfg.Width != 60 || cfg.Height != 24 {
				t.Fatalf("image: %+v %v", cfg, err)
			}
		}
	}
	const raw = "https://images.steamusercontent.com/ugc/fixture/?version=1"
	get(raw, 200)
	for _, key := range []string{"workshop.fetch", "workshop.images"} {
		e.MustRun("config", "set", key, "off")
		get(raw, 200)
		get(raw+"2", 404)
		e.MustRun("config", "set", key, "on")
	}
	if calls != 1 {
		t.Fatalf("got %d downloads, want 1", calls)
	}
}

// /preview/<id> serves the thumbnail, and making it (a full decode) does not hold the
// page lock (16 §8.4). Not parallel: it replaces previewOf.
func TestPreviewHandlerDoesNotHoldSharedLock(t *testing.T) {
	e, api, _ := fixture(t)
	img := image.NewNRGBA(image.Rect(0, 0, 1200, 600))
	for i := range img.Pix {
		img.Pix[i] = uint8(i)
	}
	var pic bytes.Buffer
	png.Encode(&pic, img)
	if err := os.WriteFile(filepath.Join(e.Workshop, "1001", "About", "Preview.png"), pic.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	m, err := ix.ResolveOne("ws:1001")
	if err != nil {
		t.Fatal(err)
	}
	api.Board()

	started, release := make(chan struct{}), make(chan struct{})
	var once, freed sync.Once
	free := func() { freed.Do(func() { close(release) }) }
	real := previewOf
	// Cleanups run last first: free the held request before the fixture closes the API.
	t.Cleanup(func() { free(); previewOf = real })
	previewOf = func(a *app.App, pt app.PreviewTarget) (string, int, int, error) {
		once.Do(func() { close(started) })
		<-release
		return real(a, pt)
	}
	h := handler(api, fstest.MapFS{})
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/preview/"+m.ID, nil))
		done <- rec
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the thumbnail was never made")
	}
	stampResponds(t, api)
	free()
	rec := <-done
	if rec.Code != 200 {
		t.Fatalf("preview: %d", rec.Code)
	}
	got, err := png.DecodeConfig(rec.Body)
	if err != nil || got.Width != app.PreviewWidth || got.Height != 180 {
		t.Fatalf("thumbnail: %+v %v", got, err)
	}
}

func TestPreviewThumbHandler(t *testing.T) {
	e, api, _ := fixture(t)
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewNRGBA(image.Rect(0, 0, 1200, 600))); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(e.Workshop, "1001", "About", "Preview.png")
	if err := os.WriteFile(src, pic.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	m, err := ix.ResolveOne("ws:1001")
	if err != nil {
		t.Fatal(err)
	}
	api.Board()
	h := handler(api, fstest.MapFS{})
	get := func(id string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/preview/"+id+"?w=thumb", nil))
		return rec
	}
	first := get(m.ID)
	if first.Code != 200 || first.Header().Get("Cache-Control") != "max-age=86400" || first.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("response: %d %v", first.Code, first.Header())
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(first.Body.Bytes()))
	if err != nil || cfg.Width != 192 || cfg.Height != 96 {
		t.Fatalf("thumb: %+v %v", cfg, err)
	}
	// A repeat serves the same generated file, including Last-Modified.
	second := get(m.ID)
	if !bytes.Equal(first.Body.Bytes(), second.Body.Bytes()) || first.Header().Get("Last-Modified") != second.Header().Get("Last-Modified") {
		t.Fatal("thumbnail was not kept")
	}
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	if got := get(m.ID); got.Code != 404 {
		t.Fatalf("removed picture: %d", got.Code)
	}
	if got := get("gone"); got.Code != 404 {
		t.Fatalf("unknown Mod: %d", got.Code)
	}
}

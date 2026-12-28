package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
)

func imageApp(t *testing.T, rt operationFixture) *App {
	t.Helper()
	home := t.TempDir()
	db, err := store.Open(filepath.Join(home, "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &App{Home: home, Store: db, HTTP: &http.Client{Transport: rt}}
}

const steamPicture = "https://images.steamusercontent.com/ugc/fixture/?token=private-fixture"

// An abandoned image drops out of the decode queue without needing a slot.
func TestDescImageCanceledDecode(t *testing.T) {
	for range cap(decodeSlots) {
		decodeSlots <- struct{}{}
		defer func() { <-decodeSlots }()
	}
	ctx, cancel := context.WithCancel(t.Context())
	path := filepath.Join(t.TempDir(), "cancel.png")
	done := make(chan error, 1)
	go func() {
		_, _, err := makeCachedPNGContext(ctx, path, DescImageMaxWidth, func() (io.ReadSeeker, func(), error) {
			return nil, nil, errors.New("opened abandoned picture")
		})
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled image still waiting for decode")
	}
}

// 16 §4.3: overlapping readers share a picture, even when the first reader
// leaves. Only the last cancellation stops the request; errors are shared
// for that fill, not cached for the next attempt.
func TestRule164ImageReaders(t *testing.T) {
	pic := encodePNG(t, 64, 32)
	var calls, stopped atomic.Int32
	var release chan struct{}
	a := imageApp(t, func(r *http.Request) (*http.Response, error) {
		n := calls.Add(1)
		select {
		case <-r.Context().Done():
			stopped.Add(1)
			return nil, r.Context().Err()
		case <-release:
		}
		if n == 2 {
			return nil, errors.New(r.URL.String())
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(pic))}, nil
	})
	synctest.Test(t, func(t *testing.T) {
		read := func(ctx context.Context, raw string) <-chan error {
			done := make(chan error, 1)
			go func() {
				path, w, h, err := a.DescImageContext(ctx, raw)
				if err == nil && (w != 64 || h != 32 || path == "") {
					t.Errorf("wrong picture: %dx%d", w, h)
				}
				done <- err
			}()
			synctest.Wait()
			return done
		}
		release = make(chan struct{})
		ctx, cancel := context.WithCancel(t.Context())
		first := read(ctx, steamPicture)
		other := read(t.Context(), steamPicture)
		short, stop := context.WithTimeout(t.Context(), time.Second)
		defer stop()
		last := read(short, steamPicture)
		cancel()
		if !errors.Is(<-first, context.Canceled) || !errors.Is(<-last, context.DeadlineExceeded) {
			t.Fatal("a reader did not keep its own cancellation or deadline")
		}
		close(release)
		if err := <-other; err != nil || calls.Load() != 1 || stopped.Load() != 0 {
			t.Fatalf("surviving reader: %v, calls %d, stopped %d", err, calls.Load(), stopped.Load())
		}

		raw := steamPicture + "&revision=2"
		release = make(chan struct{})
		one, two := read(t.Context(), raw), read(t.Context(), raw)
		close(release)
		for _, err := range []error{<-one, <-two} {
			if err == nil || strings.Contains(err.Error(), "private-fixture") || calls.Load() != 2 {
				t.Fatalf("failure leaked, repeated or missing: %v (%d calls)", err, calls.Load())
			}
		}
		release = make(chan struct{})
		ctx, cancel = context.WithCancel(t.Context())
		only := read(ctx, raw)
		cancel()
		synctest.Wait()
		if !errors.Is(<-only, context.Canceled) || stopped.Load() != 1 {
			t.Fatal("abandoned transfer still running")
		}
		close(release)
		if err := <-read(t.Context(), raw); err != nil || calls.Load() != 4 {
			t.Fatalf("retry: %v, calls %d", err, calls.Load())
		}
	})
}

// 16 §4.3: a redirected image remains an anonymous HTTP(S) request. Neither
// a signed URL nor a server-supplied error appears in the returned error.
func TestRule164ImageRedirectPrivacy(t *testing.T) {
	var calls atomic.Int32
	a := imageApp(t, func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.Header.Get("Referer") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("image request forwarded credentials or a referrer")
		}
		if r.URL.Host == "cdn.invalid" {
			return &http.Response{StatusCode: 403, Status: "403 private-fixture", Body: http.NoBody}, nil
		}
		location := "https://cdn.invalid/image"
		if r.URL.Query().Has("unsafe") {
			location = "https://user:private-fixture@cdn.invalid/image"
		}
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {location}}, Body: http.NoBody}, nil
	})
	u, _ := url.Parse(steamPicture)
	a.HTTP.Jar, _ = cookiejar.New(nil)
	a.HTTP.Jar.SetCookies(u, []*http.Cookie{{Name: "session", Value: "private-fixture", Path: "/"}})
	for _, raw := range []string{steamPicture, steamPicture + "&unsafe", "https://user:private-fixture@cdn.invalid/image"} {
		if path, _, _, err := a.DescImage(raw); err == nil || path != "" || strings.Contains(err.Error(), "private-fixture") {
			t.Fatalf("unexpected result: %q %v", path, err)
		}
	}
	if calls.Load() != 3 {
		t.Fatalf("redirect policy: %d requests, want 3", calls.Load())
	}
}

package netcfg

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestRule17SteadyDownload: a large download has no limit on its length, only on standing
// still (17 §2.2).
func TestRule17SteadyDownload(t *testing.T) {
	s := NewSteady(context.Background(), 20*time.Millisecond, 1)
	defer s.Stop()
	select {
	case <-s.Ctx.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("a download that brings nothing goes on")
	}
	if err := s.Err(context.Canceled); !errors.Is(err, ErrStalled) {
		t.Fatal(err)
	}

	s = NewSteady(context.Background(), 200*time.Millisecond, 1)
	defer s.Stop()
	for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		io.Copy(io.Discard, s.Read(strings.NewReader("x")))
	}
	if s.Ctx.Err() != nil {
		t.Fatal("a moving download was stopped")
	}
	s.Stop()
	if err := s.Err(io.EOF); err != io.EOF {
		t.Fatal(err)
	}
}

// TestRule17SteadyDo: a request that never answers and one whose body stops both end with
// ErrStalled; the client's own time limit does not count (17 §2.2).
func TestRule17SteadyDo(t *testing.T) {
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/body":
			w.Write([]byte("start"))
			w.(http.Flusher).Flush()
			<-done
		case "/silent":
			<-done
		case "/slow":
			for range 6 {
				w.Write([]byte("part"))
				w.(http.Flusher).Flush()
				time.Sleep(50 * time.Millisecond)
			}
		}
	}))
	defer srv.Close()
	defer close(done)
	get := func(path string, window time.Duration) (string, error) {
		req, err := http.NewRequest("GET", srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := SteadyDo(&http.Client{Timeout: 100 * time.Millisecond}, req, window, 1)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		return string(b), err
	}
	for _, path := range []string{"/silent", "/body"} {
		if _, err := get(path, 50*time.Millisecond); !errors.Is(err, ErrStalled) {
			t.Errorf("%s: %v", path, err)
		}
	}
	if s, err := get("/slow", 5*time.Second); err != nil || s != strings.Repeat("part", 6) {
		t.Errorf("a moving download ended: %q %v", s, err)
	}
}

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestRule17MapRetry: retry transient gateway failures at most twice; never retry missing data (17 §5).
func TestRule17MapRetry(t *testing.T) {
	for _, code := range []int{503, 404, 502} {
		n := 0
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n++
			if code == 503 && n == 3 {
				w.Write([]byte("ok"))
				return
			}
			w.WriteHeader(code)
		}))
		b, err := fetchMap(s.Client(), s.URL, 100, func(time.Duration) {})
		s.Close()
		if (code == 503 && (string(b) != "ok" || err != nil)) || (code != 503 && err == nil) || (code == 404 && n != 1) || (code != 404 && n != 3) {
			t.Fatal(code, n, err)
		}
	}
}

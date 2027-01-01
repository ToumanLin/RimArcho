package netcfg

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

// TestRule17ReleaseEntry: 17 §5.1. Limit just the eligible release
// redirect, never a CDN stream, authorized request or parent context.
func TestRule17ReleaseEntry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const url = "https://github.com/ToumanLin/RimArcho/releases/download/v1/file.zip"
		tr := ReleaseEntry{Base: diagnosticTransport(func(r *http.Request) (*http.Response, error) {
			select {
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-time.After(6 * time.Second):
				return &http.Response{Body: http.NoBody, StatusCode: 200}, nil
			}
		})}
		for i, u := range []string{url, url, url + "?token=test", "https://api.github.com/list", "https://release-assets.githubusercontent.com/test", "https://github.com/other/repo/releases/download/v1/file.zip"} {
			req, _ := http.NewRequestWithContext(t.Context(), "GET", u, nil)
			if i == 1 {
				req.Header.Set("Cookie", "test")
			}
			start := time.Now()
			res, e := tr.RoundTrip(req)
			if res != nil {
				res.Body.Close()
			}
			if i == 0 {
				if !errors.Is(e, context.DeadlineExceeded) || req.Context().Err() != nil || time.Since(start) != 4*time.Second {
					t.Fatal("wrong deadline", e)
				}
			} else if e != nil || time.Since(start) != 6*time.Second {
				t.Fatal("unrelated request shortened", i)
			}
		}
	})
}

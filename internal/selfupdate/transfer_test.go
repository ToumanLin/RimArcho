package selfupdate

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"testing"
	"testing/synctest"
	"time"
)

type archiveReadFunc func([]byte) (int, error)

func (f archiveReadFunc) Read(p []byte) (int, error) { return f(p) }

// TestRule17ArchiveFallback: a blocked or persistently slow GitHub request ends
// only that attempt, leaving no partial file and preserving the trusted checksum
// for another source. A severe trickle reports partial progress before failing
// in half a rate window. Caller cancellation is not a route failure (17 §2.2, §5.1).
func TestRule17ArchiveFallback(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
		wait time.Duration
	}{
		{"headers", ErrStalled, time.Minute},
		{"first byte", ErrStalled, 15 * time.Second},
		{"midstream", ErrStalled, 15 * time.Second},
		{"trickle", ErrSlow, 15 * time.Second},
		{"cancel", context.Canceled, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				data := bytes.Repeat([]byte("z"), 1<<20)
				sum := []byte(sumOf(data))
				r := &Release{Zip: Asset{Name: "test.zip", URL: "https://github.invalid/zip", Size: int64(len(data))},
					Sum: Asset{Name: "test.sha256", URL: "https://github.invalid/sum"}}
				var first context.Context
				var requests int
				c := Client{HTTP: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					requests++
					if req.URL.Path != "/zip" {
						t.Fatal("unexpected sidecar request")
					}
					if requests > 1 {
						return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}, nil
					}
					first = req.Context()
					if tc.name == "headers" {
						<-first.Done()
						return nil, first.Err()
					}
					reads := 0
					body := archiveReadFunc(func(p []byte) (int, error) {
						reads++
						if tc.name == "trickle" {
							time.Sleep(time.Second)
							return copy(p, data[:1024]), nil
						}
						if reads == 1 && tc.name != "first byte" {
							return copy(p, data), nil
						}
						if tc.name == "cancel" {
							cancel()
						}
						<-first.Done()
						return 0, first.Err()
					})
					return &http.Response{StatusCode: 200, Body: io.NopCloser(body)}, nil
				})}}
				if tc.name == "midstream" {
					c.Steady = (*http.Client).Do
				}
				start := time.Now()
				var reports int
				path, err := c.DownloadWithChecksum(ctx, r, dir, sum, func(done, total int64) {
					reports++
					if tc.name == "trickle" && (done != int64(reports)*1024 || total != r.Zip.Size) {
						t.Fatalf("report %d: %d/%d", reports, done, total)
					}
				})
				if elapsed := time.Since(start); elapsed != tc.wait || (tc.name == "trickle" && reports < 14) {
					t.Fatalf("waited %v, want %v; reports %d", elapsed, tc.wait, reports)
				}
				if path != "" || !errors.Is(err, tc.want) || requests != 1 || first.Err() == nil {
					t.Fatalf("path %q, err %v, requests %d", path, err, requests)
				}
				if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
					t.Fatalf("left files %v: %v", files, err)
				}
				if tc.name == "cancel" {
					return
				}
				if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, ErrChecksum) {
					t.Fatalf("failure blocks fallback: %v, parent %v", err, ctx.Err())
				}
				if _, err := c.DownloadWithChecksum(ctx, r, dir, sum, nil); err != nil || requests != 2 {
					t.Fatalf("verified retry: %v, requests %d", err, requests)
				}
			})
		})
	}
}

// TestRule17ArchiveSlowStart: ordinary slow starts can recover during the
// full rate window; unknown sizes also keep the full window (17 §2.2).
func TestRule17ArchiveSlowStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		timer := time.AfterFunc(time.Hour, cancel)
		timer.Stop()
		buf := make([]byte, 64<<10)
		rate := 8 << 10
		r := archiveReader{parent: ctx, timer: timer, remaining: 4 << 20, src: archiveReadFunc(func(p []byte) (int, error) {
			time.Sleep(time.Second)
			return rate, nil
		})}
		for i := 1; i <= 60; i++ {
			switch i {
			case 16:
				rate = 56 << 10
			case 31:
				r.remaining, rate = 0, 1024
			}
			_, err := r.Read(buf)
			if (i < 60 && err != nil) || (i == 60 && !errors.Is(err, ErrSlow)) {
				t.Fatalf("second %d: %v", i, err)
			}
		}
	})
}

// TestRule17ArchiveRate: no whole-download deadline, even with slow progress
// handlers. A fast start cannot conceal a later trickle (17 §2.2).
func TestRule17ArchiveRate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		timer := time.AfterFunc(time.Hour, cancel)
		timer.Stop()
		rate := archiveMinRate
		r := archiveReader{parent: ctx, timer: timer, src: archiveReadFunc(func(p []byte) (int, error) {
			time.Sleep(time.Second)
			return rate, nil
		})}
		buf := make([]byte, 64<<10)
		for i := 0; i < 90; i++ {
			if _, err := r.Read(buf); err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Minute)
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		rate = 1024
		r.remaining = 128 << 10
		for i := 1; i <= 60; i++ {
			_, err := r.Read(buf)
			if (i < 60 && err != nil) || (i == 60 && !errors.Is(err, ErrSlow)) {
				t.Fatalf("tail second %d: %v", i, err)
			}
		}
	})
}

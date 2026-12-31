package releasefeed

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// TestRule17PartWindow: 17 §5.1. Write at most two signed parts concurrently.
// One stalled part can be recovered, but an invalid archive never survives.
func TestRule17PartWindow(t *testing.T) {
	data := make([]byte, 2*PartSize+11)
	data[PartSize] = 1
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	for _, mode := range []string{"stall", "modified", "extra", "truncated", "limited", "cancel", "twice"} {
		t.Run(mode, func(t *testing.T) {
			dst := filepath.Join(t.TempDir(), "archive")
			synctest.Test(t, func(t *testing.T) {
				var calls, active, peak, leading atomic.Int32
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				start := time.Now()
				tr := fixture(func(r *http.Request) (*http.Response, error) {
					calls.Add(1)
					n := active.Add(1)
					defer active.Add(-1)
					for v := peak.Load(); n > v && !peak.CompareAndSwap(v, n); v = peak.Load() {
					}
					time.Sleep(time.Millisecond)
					code := 200
					var part []byte
					switch {
					case strings.HasSuffix(r.URL.Path, "/0.bin"):
						if leading.Add(1) == 1 && mode == "stall" || mode == "twice" {
							<-r.Context().Done()
							return nil, r.Context().Err()
						}
						part = data[:PartSize]
					case strings.HasSuffix(r.URL.Path, "/1.bin"):
						part = data[PartSize : 2*PartSize]
					case strings.HasSuffix(r.URL.Path, "/2.bin"):
						part = bytes.Clone(data[2*PartSize:])
						switch mode {
						case "extra":
							part = append(part, 0)
						case "modified":
							part[0]++
						case "truncated":
							part = part[:3]
						case "limited":
							code = 429
						case "cancel":
							cancel()
						}
					default:
						t.Errorf("unexpected part")
						code = 404
					}
					return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(part)), Header: http.Header{}}, nil
				})
				e := Download(ctx, tr, dst, digest, int64(len(data)))
				if peak.Load() != 2 || active.Load() != 0 || calls.Load() > 4 {
					t.Fatal(peak.Load(), active.Load(), calls.Load())
				}
				if mode == "stall" {
					if e != nil || calls.Load() != 4 || time.Since(start) > 21*time.Second {
						t.Fatal(e, calls.Load(), time.Since(start))
					}
				} else if _, err := os.Stat(dst); e == nil || !os.IsNotExist(err) {
					t.Fatal("invalid output", e, err)
				}
				if mode == "limited" && calls.Load() != 3 {
					t.Fatal("retried rate limit")
				}
			})
		})
	}
}

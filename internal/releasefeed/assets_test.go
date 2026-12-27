package releasefeed

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fixture func(*http.Request) (*http.Response, error)

func (f fixture) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestRule17PreviewAssets: a preview cannot be replayed as stable, and no
// incomplete or modified package can be installed from its asset server (17 §5.1).
func TestRule17PreviewAssets(t *testing.T) {
	b := make([]byte, PartSize+5)
	b[PartSize] = 7
	digest := fmt.Sprintf("%x", sha256.Sum256(b))
	pub, key, e := ed25519.GenerateKey(nil)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	r := Release{Preview, "1.3.4-network.1", digest, int64(len(b)), now.Unix(), now.Unix() + 3600}
	raw, _ := json.Marshal(r)
	env, _ := json.Marshal(Envelope{raw, ed25519.Sign(key, raw)})
	if _, e = Verify(env, pub, now); e == nil {
		t.Fatal("preview as stable")
	}
	if v, e := VerifyFor(env, pub, now, Preview); e != nil || v != r {
		t.Fatal(v, e)
	}
	for _, mode := range []string{"good", "modified", "missing", "redirect"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			tr := fixture(func(req *http.Request) (*http.Response, error) {
				if req.URL.String() != fmt.Sprintf("%s/%s/%d.bin", PreviewOrigin, digest, calls) {
					t.Fatal(req.URL)
				}
				res := &http.Response{StatusCode: 200, Header: http.Header{}}
				part := b[:PartSize]
				if calls == 1 {
					part = b[PartSize:]
					switch mode {
					case "modified":
						part = []byte("other")
					case "missing":
						res.StatusCode = 404
					case "redirect":
						res.StatusCode = 302
						res.Header.Set("Location", "https://example.org")
					}
				}
				res.Body = io.NopCloser(bytes.NewReader(part))
				calls++
				return res, nil
			})
			dst := filepath.Join(t.TempDir(), "app.zip")
			err := Download(context.Background(), tr, dst, digest, int64(len(b)))
			_, stat := os.Stat(dst)
			if calls != 2 || (err == nil) != (mode == "good") || (stat == nil) != (mode == "good") {
				t.Fatal(err, stat, calls)
			}
		})
	}
}

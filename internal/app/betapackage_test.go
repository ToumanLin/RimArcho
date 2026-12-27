package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/steamboot"
)

type betaParts func(*http.Request) (*http.Response, error)

func (f betaParts) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestRule17BetaPackage: beta payloads try their own anonymous Steam item
// before the same pinned bytes on the Worker, never after cancellation (17 §5.1).
func TestRule17BetaPackage(t *testing.T) {
	for _, id := range []uint64{steamboot.BetaClient, steamboot.BetaRSC} {
		for _, mode := range []string{"steam", "fallback", "bad", "cancel"} {
			ctx, stop := context.WithCancel(context.Background())
			path := filepath.Join(t.TempDir(), "package")
			digest := fmt.Sprintf("%x", sha256.Sum256([]byte("ok")))
			calls := 0
			tr := betaParts(func(r *http.Request) (*http.Response, error) {
				calls++
				body := "ok"
				if mode == "bad" {
					body = "no"
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			err := betaPackage(ctx, id, path, digest, 2, tr, func(_ context.Context, item uint64, dst, sum string) error {
				if item != id || item == steamboot.Client || item == steamboot.RSC || sum != digest || calls != 0 {
					t.Fatal(item)
				}
				if mode == "steam" {
					return os.WriteFile(dst, []byte("ok"), 0600)
				}
				if mode == "cancel" {
					stop()
				}
				return errors.New("offline")
			})
			stop()
			data, read := os.ReadFile(path)
			ok := mode == "steam" || mode == "fallback"
			if (err == nil) != ok || ok && string(data) != "ok" || !ok && !os.IsNotExist(read) || (calls == 1) != (mode == "bad" || mode == "fallback") {
				t.Fatal(mode, err, calls)
			}
		}
	}
}

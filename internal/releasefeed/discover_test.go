package releasefeed

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

// TestRule17PreviewDiscovery: 17 §5.1. Bound a slow GitHub listing only
// with a usable signed update. Cancellation joins both operations.
func TestRule17PreviewDiscovery(t *testing.T) {
	for _, mode := range []string{"available", "invalid", "stale", "timely", "late-feed", "cancel", "already-canceled"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if mode == "already-canceled" {
					cancel()
				}
				start := time.Now()
				joined := false
				listing := func(c context.Context) (string, error) {
					defer func() { joined = true }()
					delay := 6 * time.Second
					if mode == "timely" {
						delay = time.Second
					}
					select {
					case <-time.After(delay):
						return "newer", nil
					case <-c.Done():
						return "", c.Err()
					}
				}
				signed := func(c context.Context) (Release, error) {
					if mode == "already-canceled" {
						t.Error("started after cancellation")
					}
					if mode == "cancel" {
						cancel()
						return Release{}, c.Err()
					}
					if mode == "invalid" {
						return Release{}, ErrInvalid
					}
					if mode == "late-feed" {
						time.Sleep(2 * time.Second)
					} else {
						time.Sleep(250 * time.Millisecond)
					}
					return Release{Product: Preview}, nil
				}
				result, err, _, feedErr := Discover(ctx, listing, signed, func(v Release) bool { return mode != "stale" })
				if mode == "already-canceled" {
					if joined || err == nil || feedErr == nil {
						t.Fatal("canceled")
					}
					return
				}
				if !joined {
					t.Fatal("leaked lookup")
				}
				want := 1500 * time.Millisecond
				switch mode {
				case "cancel":
					want = 0
				case "timely":
					want = time.Second
				case "late-feed":
					want = 2 * time.Second
				case "stale", "invalid":
					want = 6 * time.Second
				}
				full := mode == "timely" || mode == "invalid" || mode == "stale"
				if time.Since(start) != want || full != (err == nil && result == "newer") || ctx.Err() != nil && mode != "cancel" {
					t.Fatalf("elapsed %v result %s err %v", time.Since(start), result, err)
				}
			})
		})
	}
}

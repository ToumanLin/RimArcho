package releasefeed

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// TestRule17FeedPair: 17 §5.1. Only beta checks overlap the two manifests.
// Stable is mandatory and a preview cannot prolong a failed stable check.
func TestRule17FeedPair(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		a, b, err := ReadPair(t.Context(), true, func(ctx context.Context, p string) (Release, error) {
			time.Sleep(time.Second)
			return Release{Product: p}, nil
		})
		if err != nil || a.Product != Product || b.Product != Preview || time.Since(start) != time.Second {
			t.Fatal(a, b, err, time.Since(start))
		}
		joined := false
		_, b, err = ReadPair(t.Context(), true, func(ctx context.Context, p string) (Release, error) {
			if p == Product {
				return Release{}, ErrInvalid
			}
			<-ctx.Done()
			joined = true
			return Release{Product: p}, nil
		})
		if !joined || !errors.Is(err, ErrInvalid) || b != (Release{}) {
			t.Fatal("failed stable published a preview or leaked work")
		}
	})
}
func TestOptionalFeed(t *testing.T) {
	for _, beta := range []bool{false, true} {
		called := false
		a, b, e := ReadPair(t.Context(), beta, func(ctx context.Context, p string) (Release, error) {
			if p == Preview {
				called = true
				return Release{Product: p}, ErrInvalid
			}
			return Release{Product: p}, nil
		})
		if e != nil || a.Product != Product || b != (Release{}) || called != beta {
			t.Fatal(a, b, e, called)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _, err := ReadPair(ctx, true, func(context.Context, string) (Release, error) { panic("request after cancellation") })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

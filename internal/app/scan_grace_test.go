package app

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

// #34, 05 §5.7: cancelling a check also cancels its final grace period.
// A stalled read must not turn cancellation into a further second of waiting.
func TestScanCancelledDuringGrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, elapsed := range []time.Duration{0, 9500 * time.Millisecond} {
			ctx, cancel := context.WithCancel(t.Context())
			worker, stop := context.WithCancel(t.Context())
			s := secScan{cancel: stop, done: make(chan struct{}), left: 1}
			time.AfterFunc(elapsed, cancel)
			start := time.Now()
			n, left := s.wait(ctx, 10*time.Second)
			if got := time.Since(start); got != elapsed || n != 0 || left != 1 || worker.Err() == nil {
				t.Fatalf("cancel at %s: waited %s, scanned %d, left %d, worker %v", elapsed, got, n, left, worker.Err())
			}
		}
	})
}

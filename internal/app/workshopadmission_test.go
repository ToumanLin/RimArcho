package app

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// TestRule17WarmAdmission: a refresh waiting for metadata capacity must not
// monopolize the anonymous Steam pipe, and each batch check needs a file slot (17 §2.2).
func TestRule17WarmAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		for i := 0; i < 8; i++ {
			free, err := netcfg.TransferSlot(ctx, i >= 5)
			if err != nil {
				t.Fatal(err)
			}
			defer free()
		}
		var w warmSteam
		w.init()
		defer w.close()
		done := make(chan error, 2)
		go func() {
			done <- w.run(netcfg.WithPriority(ctx, netcfg.PriorityBackground), "never", warmJob{Op: "details", Items: []uint64{1}}, nil)
		}()
		go func() { done <- new(anonymousSession).run(ctx, "never", "stage", 1, map[string]any{}, nil) }()
		synctest.Wait()
		if len(w.gate) != 0 || len(done) != 0 {
			t.Errorf("queued jobs: gate=%d finished=%d", len(w.gate), len(done))
		}
		cancel()
		for range 2 {
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Errorf("queued: %v", err)
			}
		}
	})
}

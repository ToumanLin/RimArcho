package app_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 16 §10 "Background work": at most four threads, at most two while a RimWorld process runs,
// never more than half the processor's threads.
func TestRule1610BackgroundWorkersWhileGameRuns(t *testing.T) {
	for _, threads := range []int{4, 8, 16, 32, 64} {
		if n := app.BackgroundWorkers(threads, true); n > 2 {
			t.Errorf("BackgroundWorkers(%d, game running) = %d, want at most 2", threads, n)
		}
		if n := app.BackgroundWorkers(threads, false); n > 4 || n > threads/2 {
			t.Errorf("BackgroundWorkers(%d) = %d, want at most 4 and half the threads", threads, n)
		}
	}
}

package store

import (
	"testing"
	"time"
)

// An analysis write's gap after a chunk grows with the time the chunk held the write lock,
// to just over SQLite's longest busy sleep (100 ms), so a small write that backed off that
// far still lands in a gap on a slow machine (board sqlite-busy-slow). Short chunks keep
// the 20 ms gap.
func TestAnalysisPauseFollowsChunkTime(t *testing.T) {
	for _, c := range []struct{ held, want time.Duration }{
		{30 * time.Millisecond, 20 * time.Millisecond},
		{40 * time.Millisecond, 20 * time.Millisecond},
		{120 * time.Millisecond, 60 * time.Millisecond},
		{200 * time.Millisecond, 100 * time.Millisecond},
		{2 * time.Second, 110 * time.Millisecond},
	} {
		if got := analysisPause(c.held); got != c.want {
			t.Errorf("held %v: pause %v, want %v", c.held, got, c.want)
		}
	}
}

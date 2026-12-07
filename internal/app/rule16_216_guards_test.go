package app

import (
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// 16 §2.16: the file queue and scanning exclude each other: while the window's Gate says a
// scan runs, a Files task touches no item; it goes on once the scan ends.
func TestRule16216FileQueueWaitsForScan(t *testing.T) {
	t.Parallel()
	ts := OpenTasks(filepath.Join(t.TempDir(), "tasks.json"))
	var scanning atomic.Bool
	scanning.Store(true)
	var touched atomic.Int32
	ts.Gate = func(lane string) bool { return lane != LaneFiles || !scanning.Load() }
	ts.Do = func(kind, ref string) error {
		if scanning.Load() {
			t.Errorf("item %s touched while a scan runs", ref)
		}
		touched.Add(1)
		return nil
	}
	sub := ts.Submit("delete", LaneFiles, "2 mods", items("a", "b"))
	time.Sleep(50 * time.Millisecond)
	if n := touched.Load(); n != 0 {
		t.Fatalf("%d items done while the scan runs", n)
	}
	scanning.Store(false)
	if got := waitEnded(t, ts, sub.ID); got.State != TaskDone || touched.Load() != 2 {
		t.Fatalf("after the scan: state %s, %d items done", got.State, touched.Load())
	}
}

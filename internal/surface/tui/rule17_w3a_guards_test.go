package tui

import (
	"math"
	"runtime/debug"
	"testing"
)

// TestRule17W3ATuneProcessSettings: 17 §7.3: the TUI process runs with a 256 MiB soft memory
// limit, GOGC 50 and a 256 KiB SQLite page cache (cache_size -256).
func TestRule17W3ATuneProcessSettings(t *testing.T) {
	e, _ := fixture(t)
	defer debug.SetGCPercent(debug.SetGCPercent(100))
	defer debug.SetMemoryLimit(math.MaxInt64)
	TuneProcess(e.App)
	if limit := debug.SetMemoryLimit(-1); limit != 256<<20 {
		t.Errorf("memory limit %d, want 256 MiB", limit)
	}
	if gc := debug.SetGCPercent(50); gc != 50 {
		t.Errorf("GOGC %d, want 50", gc)
	}
	var pages int
	if err := e.App.Store.DB.QueryRow("PRAGMA cache_size").Scan(&pages); err != nil || pages != -256 {
		t.Errorf("cache_size %d (%v), want -256", pages, err)
	}
}

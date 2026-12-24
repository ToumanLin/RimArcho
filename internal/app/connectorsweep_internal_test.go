package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A download whose RimArcho was killed leaves its staging folder, a whole Mod (142 MB in the
// pre-release run of 2026-12-23): the next download removes it once it is a day old.
func TestConnectorSweepsAbandonedTransfers(t *testing.T) {
	base, now := t.TempDir(), time.Now()
	for name, age := range map[string]time.Duration{".archo-tmp-old": 25 * time.Hour, ".archo-tmp-new": time.Hour, "steamapps": 90 * time.Hour} {
		dir := filepath.Join(base, name)
		if err := os.MkdirAll(filepath.Join(dir, "42"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(dir, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	sweepTransfers(base, now)
	for name, want := range map[string]bool{".archo-tmp-old": false, ".archo-tmp-new": true, "steamapps": true} {
		if _, err := os.Stat(filepath.Join(base, name)); (err == nil) != want {
			t.Errorf("%s: kept=%v, want %v", name, err == nil, want)
		}
	}
}

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 17 §7.5: ChildAnalyze refuses to launch a child from inside a Go test binary (it would run
// the tests again, recursively); tests set App.AnalyzeRunner instead.
func TestRule17ChildAnalyzeRefusesInTestBinary(t *testing.T) {
	err := ChildAnalyzeClocked("", t.TempDir(), "env", "", "", false, false, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "test binary") {
		t.Fatalf("child analysis from a test binary: %v", err)
	}
}

// 17 §5.1 "Known-bad list": the signed list is fetched at most once every 24 hours,
// whatever updates.interval says.
func TestRule17KnownBadDaily(t *testing.T) {
	if KnownBadInterval != 24*time.Hour {
		t.Fatalf("KnownBadInterval %v, want 24h", KnownBadInterval)
	}
}

// 17 §3: config.toml holds only tombstone_days, default 90; a missing file reads as the
// defaults, and other keys are not settings (those live in the database's meta table).
func TestRule17ConfigTOMLDefaults(t *testing.T) {
	dir := t.TempDir()
	c, err := LoadConfig(filepath.Join(dir, "config.toml"))
	if err != nil || c.TombstoneDays != 90 {
		t.Fatalf("missing config.toml: %+v %v, want tombstone_days 90", c, err)
	}
	p := filepath.Join(dir, "written.toml")
	if err := os.WriteFile(p, []byte("# comment\n[section]\ntombstone_days = 30\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, err := LoadConfig(p); err != nil || c.TombstoneDays != 30 {
		t.Fatalf("config.toml with tombstone_days 30: %+v %v", c, err)
	}
}

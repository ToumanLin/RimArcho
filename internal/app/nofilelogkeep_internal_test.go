package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The kept copy of the player's 1.7 logs (02 §1, user decision 2026-12-15) waits while the
// -NoFileLog run may still be going, and after a real run that pushed the stub to
// Player-prev.log, the player's earlier log takes the stub's place there.
func TestKeptLogsWaitThenReplaceAPushedStub(t *testing.T) {
	home, logs := t.TempDir(), t.TempDir()
	a := &App{Home: home}
	keep := a.keptLogsDir()
	write := func(p, s string, at time.Time) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	t0 := time.Now().Add(-time.Hour)
	cur, prev := filepath.Join(logs, "Player.log"), filepath.Join(logs, "Player-prev.log")
	write(cur, "=== Waylith log ===\nmine\n", t0)
	if err := os.MkdirAll(keep, 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(keep, "Player.log"), "=== Waylith log ===\nmine\n", t0)
	write(filepath.Join(keep, "from"), logs, t0)

	// the run is still going: Player.log is the player's, as kept; nothing moves
	a.restoreDefaultLogs(nil)
	if !exists(filepath.Join(keep, "from")) {
		t.Fatal("the copy was dropped while the run may still be going")
	}

	// the run's stub, then a real run: Player.log is that run's, the stub in Player-prev.log
	stub := "=== RimWorld by Ludeon Studios log ===\nCommand:   RimWorld.dll -savedatafolder=" + filepath.Join(home, "own") + " -NoFileLog\n\n"
	write(prev, stub, t0.Add(time.Minute))
	write(cur, "=== Waylith log ===\na later run\n", t0.Add(2*time.Minute))
	a.restoreDefaultLogs(nil)
	if b, _ := os.ReadFile(cur); string(b) != "=== Waylith log ===\na later run\n" {
		t.Fatalf("the later run's log was replaced: %q", b)
	}
	if b, _ := os.ReadFile(prev); string(b) != "=== Waylith log ===\nmine\n" {
		t.Fatalf("Player-prev.log is %q, want the player's earlier log", b)
	}
	if exists(filepath.Join(keep, "from")) {
		t.Fatal("the copy was kept after it was put back")
	}
}

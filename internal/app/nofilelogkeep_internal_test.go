package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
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

// A failed replacement keeps both copies and their origin for the next read (03 §6.3).
func TestKeptLogsRetry(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"Player.log", "Player-prev.log"} {
		t.Run(name, func(t *testing.T) {
			logs := t.TempDir()
			a := &App{Home: t.TempDir()}
			keep := a.keptLogsDir()
			if err := os.MkdirAll(keep, 0755); err != nil {
				t.Fatal(err)
			}
			write := func(dir, name, text string) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0644); err != nil {
					t.Fatal(err)
				}
			}
			read := func(dir, name string) string {
				b, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			write(keep, "from", logs)
			write(keep, "Player.log", "latest")
			write(keep, "Player-prev.log", "older")
			write(logs, "Player.log", "=== RimWorld by Ludeon Studios log ===\nCommand:   RimWorld.dll -NoFileLog\n\n")
			write(logs, "Player-prev.log", "latest")
			block := filepath.Join(logs, name+".rimarcho-tmp")
			if err := os.Mkdir(block, 0755); err != nil {
				t.Fatal(err)
			}
			if err := a.restoreDefaultLogs(nil); err == nil {
				t.Fatal("recovery failure not reported")
			}
			// A launch must not discard a pending recovery for a fresh copy.
			if err := a.keepDefaultLogs(&env.Environment{GameVersion: "1.7", GameRoot: t.TempDir()}); err != nil {
				t.Fatal(err)
			}
			if read(logs, "Player-prev.log") != "latest" || read(keep, "from") != logs {
				t.Fatal("lost shifted log or origin")
			}
			if err := os.Remove(block); err != nil {
				t.Fatal(err)
			}
			a.restoreDefaultLogs(nil)
			if read(logs, "Player.log") != "latest" || read(logs, "Player-prev.log") != "older" || exists(filepath.Join(keep, "from")) {
				t.Fatal("retry did not restore both logs")
			}
		})
	}
}

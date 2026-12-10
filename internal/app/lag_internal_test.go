package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRule19LagRunLimit: the lag analysis's test run is limited by twice the last load time
// plus the few minutes Archo Monitor's stages take, not by the ticks it asks for to keep
// the run from stopping at an autosave (a limit of 925 hours before); a run that never
// loaded the save is reported by its own reason, not as an Archo Monitor too old (19 §10, 20 §2).
func TestRule19LagRunLimit(t *testing.T) {
	t.Parallel()
	runs := t.TempDir()
	prev := filepath.Join(runs, "20261210-080000")
	if err := os.MkdirAll(prev, 0o755); err != nil {
		t.Fatal(err)
	}
	rep := `{"status":"save","args":[],"save":{"name":"Colony"},"load_seconds":90,"ticks":4000}`
	if err := os.WriteFile(filepath.Join(prev, "report.json"), []byte(rep), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := testRunTimeout(runs, "", "save", lagTicks, lagAfterLoad), 3*time.Minute+lagAfterLoad; got != want {
		t.Fatalf("lag run limit %s, want %s", got, want)
	}
	if got := testRunTimeout(runs, "", "save", lagTicks, lagAfterLoad); got > time.Hour {
		t.Fatalf("lag run limit %s", got)
	}
	// an ordinary save run still counts its ticks
	if got, want := testRunTimeout(runs, "", "save", 4000+36000, 0), 3*time.Minute+20*time.Minute; got != want {
		t.Fatalf("save run limit %s, want %s", got, want)
	}
	for _, s := range []string{"offline-failed", "steam-touched", "start-failed", "timeout", "crashed"} {
		if !lagRunFailed(s) {
			t.Errorf("%s: not taken for a run that never loaded the save", s)
		}
	}
	for _, s := range []string{"save", "exited", "incomplete"} {
		if lagRunFailed(s) {
			t.Errorf("%s: taken for a failed run", s)
		}
	}
}

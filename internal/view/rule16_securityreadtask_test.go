package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule16SecurityReadTaskGoesToCanItRun: 16 §2.16: a background task's "go to" opens the
// page that shows what it did. Reading new Mods for what they can do ends in Can it run's
// security items, so its row offers "go to can it run", not "go to updates" (1.1.11 VM round
// V3, nit 10); a rescan still goes to the updates.
func TestRule16SecurityReadTaskGoesToCanItRun(t *testing.T) {
	gotoOf := func(kind string) string {
		for _, a := range taskActs(&app.Task{Kind: kind, State: app.TaskDone, Lane: app.LaneSelf}, nil) {
			if a.ID == "goto" {
				return a.Label
			}
		}
		return ""
	}
	if got, want := gotoOf(TaskSecurityRead), Tf("go to %s", T("can it run")); got != want {
		t.Errorf("security read: %q, want %q", got, want)
	}
	if got, want := gotoOf(TaskScan), Tf("go to %s", T("updates")); got != want {
		t.Errorf("rescan: %q, want %q", got, want)
	}
}

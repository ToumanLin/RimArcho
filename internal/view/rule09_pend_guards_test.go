package view_test

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule09PLaunchRefusalBeforeAsk: 09 §2: before a launch the window asks about missing
// required mods, but a launch that is refused anyway (here a game already running) says so
// first instead of asking, and nothing launches.
func TestRule09PLaunchRefusalBeforeAsk(t *testing.T) {
	t.Parallel()
	e := b8Env(t)
	e.MustRun("disable", "pkg:brrainz.harmony")
	e.App.GameProbe = func(root string) *app.GameRun {
		return &app.GameRun{PID: 4242, Exe: root + `\RimWorldWin64.exe`, Started: e.Now().Add(-5 * time.Minute)}
	}
	o := view.RunAsking(e.App, view.ListLaunch)
	if o.Refused == nil || len(o.Confirm) != 0 {
		t.Fatalf("a refused launch asked first: %+v", o)
	}
	if len(e.Launched) != 0 {
		t.Fatalf("launched: %v", e.Launched)
	}
}

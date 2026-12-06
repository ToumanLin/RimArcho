package app_test

import (
	"os"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// 19 §6: the Monitor directory at its default place is RimArcho's own cache. Deleted, it is
// made again and the bundled Monitor put back, never a folder to relocate (VM 2026-12-06 V3
// bug 3: a "directories need relocating" modal on every start, "up to date" for a path
// that was gone).
func TestMonitorCacheDeleted(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.App.MonitorBundle = monitorBundle(t, e, "0.9.0")
	e.MustRun("monitor", "install")
	if err := os.RemoveAll(monitorDir(e)); err != nil {
		t.Fatal(err)
	}
	dirs, err := e.App.ManagedDirectories()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if d.ID == "monitor" && d.Status != "unused" {
			t.Fatalf("the deleted cache is a folder to locate: %+v", d)
		}
	}
	out := e.MustRun("monitor", "install")
	if !strings.Contains(out, "installed 0.9.0") || strings.Contains(out, "unavailable") || strings.Contains(out, "up to date") {
		t.Fatalf("monitor install after the folder was deleted:\n%s", out)
	}
	ms, err := e.App.MonitorState()
	if err != nil || ms.InPlan == nil || !source.HasAbout(ms.InPlan.RealPath) {
		t.Fatalf("Monitor state: %+v, %v", ms, err)
	}

	// A folder the player chose (monitor.dir) is theirs: missing, it is unavailable and
	// nothing is made there; the check says so and never "up to date".
	elsewhere := t.TempDir() + `\gone`
	e.MustRun("config", "set", "monitor.dir", elsewhere)
	out = e.MustRun("monitor", "install")
	if strings.Contains(out, "up to date") || !strings.Contains(out, "unavailable") {
		t.Fatalf("monitor install, chosen folder missing:\n%s", out)
	}
	if _, err := os.Stat(elsewhere); !os.IsNotExist(err) {
		t.Fatalf("a chosen folder was made: %v", err)
	}
}

// VM 2026-12-06 V3 bug 7: with a Workshop copy as new as the bundled one, deleting the
// Monitor directory left its local Instance in the plan (`src:monitor missing; instances
// kept`); the plan now moves to the Workshop copy.
func TestMonitorCacheDeletedWorkshopCopy(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("disable", "pkg:gone.mod")
	e.App.MonitorBundle = monitorBundle(t, e, "0.10.0")
	e.MustRun("monitor", "install")
	subscribeMonitor(t, e, "9999", "0.9.0")
	scanNow(t, e)
	if ms, err := e.App.MonitorState(); err != nil || ms.InPlan == nil || ms.InPlan.Kind == source.Workshop {
		t.Fatalf("before: %+v, %v", ms, err)
	}
	e.App.MonitorBundle = monitorBundle(t, e, "0.9.0")
	if err := os.RemoveAll(monitorDir(e)); err != nil {
		t.Fatal(err)
	}
	out := e.MustRun("scan")
	if strings.Contains(out, "instances kept") {
		t.Fatalf("scan kept the deleted copies:\n%s", out)
	}
	ms, err := e.App.MonitorState()
	if err != nil || ms.InPlan == nil || ms.InPlan.Kind != source.Workshop {
		t.Fatalf("plan does not use the Workshop copy: %+v, %v\n%s", ms, err, out)
	}
}

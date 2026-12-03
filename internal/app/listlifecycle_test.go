package app_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// Launched from RimArcho, then edited and saved, then started from Steam: the log is the
// Steam run's, which played the saved list, not the earlier launch's (06 §4; VM round V1
// bug 10: errors shown as none).
func TestLogAfterSaveBelongsToTheWrite(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture() // plan:default launched 30 minutes before the log
	e.Advance(-10 * time.Minute)
	e.MustRun("disable", "pkg:tester.manual")
	e.MustRun("save")
	e.Advance(10 * time.Minute)
	r := logRun(t, e)
	if r.Stale() || !r.Source.ByWrite || r.Source.Launch != nil || r.Source.Plan != "default" {
		t.Fatalf("Steam run after the save: %+v %+v", r, r.Source)
	}
	if out := e.MustRun("problems"); !strings.Contains(out, "current (from plan:default as saved at ") {
		t.Fatal(out)
	}

	// Switched to another plan and saved it: the Steam run played that plan.
	e.Advance(-5 * time.Minute)
	newPlan(t, e, "other")
	usePlan(t, e, "other")
	e.MustRun("enable", "pkg:tester.manual")
	e.MustRun("save")
	e.Advance(5 * time.Minute)
	if r := logRun(t, e); r.Stale() || !r.Source.ByWrite || r.Source.Plan != "other" {
		t.Fatalf("Steam run after saving another plan: %+v %+v", r, r.Source)
	}
	usePlan(t, e, "default")
	if r := logRun(t, e); !r.OtherRun || r.Source.Plan != "other" {
		t.Fatalf("seen from the plan launched earlier: %+v %+v", r, r.Source)
	}
}

// A save while the launched game still runs does not change what that run plays: its log
// stays the launch's, and is stale because the list changed since (06 §4).
func TestLogOfARunSavedDuringStaysTheLaunch(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	en, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	e.App.GameProbe = func(root string) *app.GameRun {
		if root == en.GameRoot {
			return &app.GameRun{PID: 42, Started: e.Now().Add(-30 * time.Minute), ArgsKnown: true}
		}
		return nil
	}
	e.Advance(-10 * time.Minute)
	e.MustRun("disable", "pkg:tester.manual")
	e.MustRun("save")
	e.Advance(10 * time.Minute)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	r := logRun(t, e)
	if r.Source.Launch == nil || r.Source.ByWrite || !r.Changed {
		t.Fatalf("saved during the launched run: %+v %+v", r, r.Source)
	}

	// The next save with no game running is what a later Steam start plays.
	e.Advance(-5 * time.Minute)
	e.MustRun("enable", "pkg:tester.manual")
	e.MustRun("save")
	e.Advance(5 * time.Minute)
	if r := logRun(t, e); !r.Source.ByWrite || r.Stale() {
		t.Fatalf("saved after the run: %+v %+v", r, r.Source)
	}
}

// Undoing an outside change that was loaded puts back the plan's list as it was stored,
// not as this game read it: an entry that was missing when saved stays a missing entry
// (healed again when read), like the undo of any edit (07 §4.3).
func TestUndoOutsideLoadRestoresTheStoredList(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "A"), testkit.Sample("tester.a", "Alpha"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a", "tester.later")
	e.AddEnv(false)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	stored := st.WS.Entries
	if !strings.Contains(stored, "tester.later") {
		t.Fatalf("the missing entry is not stored by its packageId: %s", stored)
	}
	// Installed since: this game now reads the entry as the installed copy.
	e.WriteMod(filepath.Join(e.Game, "Mods", "Later"), testkit.Sample("tester.later", "Later"))
	e.MustRun("scan")
	e.Advance(time.Minute)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.later")
	st, err = e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if st.WS.OriginKind != "external" {
		t.Fatalf("the outside change was not loaded: %+v %v", st.WS, st.Notices)
	}
	if _, _, err := e.App.UndoRedo(false); err != nil {
		t.Fatal(err)
	}
	ws, err := e.App.Store.Workspace(st.Plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ws.Entries != stored {
		t.Fatalf("undo stored %s, the plan had %s", ws.Entries, stored)
	}
}

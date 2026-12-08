package app_test

// Wave-3 (full 07 sample) guards for 07 rules whose named guard did not fail under a
// mutation (docs/prune/wave3/w3-07-full.tsv).

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 07 §3.1: undo steps are not versions: edits, undo and redo add none.
func TestRule07FUndoStepsAreNotVersions(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	before := e.App.Store.VersionCount(st.Plan.ID)
	e.MustRun("enable", refOf(t, e, "B", ""))
	for _, redo := range []bool{false, true} {
		if _, _, err := e.App.UndoRedo(redo); err != nil {
			t.Fatal(err)
		}
	}
	if got := e.App.Store.VersionCount(st.Plan.ID); got != before {
		t.Fatalf("versions after an edit, undo and redo: %d, want %d", got, before)
	}
}

// 07 §1.5: adding Archo Monitor to a plan is one undo step named MonitorAddOp, in that
// plan's own undo stack also when it is not the current plan.
func TestRule07FMonitorAddIsOneNamedStep(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("plan", "new", "other", "--from", "current")
	e.App.MonitorBundle = monitorBundle(t, e, "0.9.0")
	e.MustRun("monitor", "install")
	for _, name := range []string{"default", "other"} {
		p, err := e.App.Store.PlanByName(name)
		if err != nil || p == nil {
			t.Fatalf("plan %s: %v", name, err)
		}
		step, err := e.App.Store.PeekStep(p.ID, "undo")
		if err != nil || step == nil || step.Op != app.MonitorAddOp {
			t.Fatalf("plan %s: newest undo step %+v (%v), want op %q", name, step, err, app.MonitorAddOp)
		}
	}
}

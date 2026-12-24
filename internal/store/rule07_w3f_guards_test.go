package store

// Wave-3 (full 07 sample) guards for store rules whose named guard did not fail under a
// mutation (docs/prune/wave3/w3-07-full.tsv).

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/loadout"
)

func rule07fStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "rimarcho.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// 07 §1.2: a plan's reset question record (external-reset:<plan ID>) is deleted with the plan.
func TestRule07FDeletePlanDropsItsResetRecord(t *testing.T) {
	s := rule07fStore(t)
	p, err := s.CreatePlan("", "doomed", time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetMeta(ResetKey(p.ID), `[{"root":"x","version":2}]`); err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePlan(p.ID); err != nil {
		t.Fatal(err)
	}
	if v := s.Meta(ResetKey(p.ID)); v != "" {
		t.Fatalf("the deleted plan's reset record survives (a new plan with its ID would inherit it): %q", v)
	}
}

// 07 §1.2: a removed plan's launch records stay, and a new plan never gets the ID they name:
// it has no last run of its own until it is played.
func TestRule07NewPlanInheritsNoLaunch(t *testing.T) {
	s := rule07fStore(t)
	old, err := s.CreatePlan("", "played", time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddLaunchRecord(&LaunchRecord{Started: time.Unix(5, 0), Method: "direct", PlanID: old.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePlan(old.ID); err != nil {
		t.Fatal(err)
	}
	p, err := s.CreatePlan("", "new", time.Unix(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	if at := s.LastPlanLaunch(p.ID); !at.IsZero() {
		t.Fatalf("the new plan %d shows the removed plan %d's launch at %v", p.ID, old.ID, at)
	}
}

// 07 §2.2: undoing to an old step without a staging snapshot restores the entries only and
// drops from staging the items that step enables.
func TestRule07FLegacyUndoDropsEnabledStaged(t *testing.T) {
	s := rule07fStore(t)
	p, err := s.CreatePlan("", "legacy", time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	staged := loadout.List{}.Encode()
	enabled := loadout.List{{Instance: "mod-a"}}.Encode()
	ws := &Workspace{PlanID: p.ID, Entries: staged, Updated: time.Unix(2, 0)}
	if err := s.SetWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMeta(StageKey(p.ID), `[{"i":"mod-a","p":1},{"i":"mod-b"}]`); err != nil {
		t.Fatal(err)
	}
	// An undo step written before steps carried staging: staging is NULL.
	if _, err := s.DB.Exec(`INSERT INTO workspace_undo(plan_id, stack, entries, op) VALUES(?,?,?,?)`, p.ID, "undo", enabled, "stage"); err != nil {
		t.Fatal(err)
	}
	step, err := s.PeekStep(p.ID, "undo")
	if err != nil || step == nil || step.Staging != nil {
		t.Fatalf("legacy step: %+v %v", step, err)
	}
	w := *ws
	w.Entries = step.Entries
	if err := s.RestoreStep(&w, staged, "undo", "redo", *step); err != nil {
		t.Fatal(err)
	}
	got := s.Meta(StageKey(p.ID))
	if strings.Contains(got, `"mod-a"`) || !strings.Contains(got, `"mod-b"`) {
		t.Fatalf("staging after the legacy undo: %s (want mod-a dropped, mod-b kept)", got)
	}
}

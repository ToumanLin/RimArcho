package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
)

// 16 §7 row marks: every reason behind a row's mark says what kind of problem it is, so the
// row can draw the kind as a shape and the status as a colour. The kind follows the Can it
// run group (missing dependencies, conflicts, last run, hidden Mods) and, in "this list", the
// problem code (order, enabled twice, replacement, missing entry, cannot load, version); a
// question or anything else has no kind and keeps its status's icon. A Mod's own known error
// is not a conflict. The version-only reminder keeps its kind with its quiet status.
func TestRule16RowMarkKinds(t *testing.T) {
	t.Parallel()
	cases := []struct {
		n    Need
		want string
	}{
		{Need{Group: GroupDeps, Status: StatusErr, code: "dep.missing"}, MarkDep},
		{Need{Group: GroupDeps, Status: StatusWarn, code: "patch.no-match"}, MarkDep},
		{Need{Group: GroupConflict, Status: StatusErr, code: "incompat.active"}, MarkConflict},
		{Need{Group: GroupConflict, Status: StatusWarn, code: "combo.known-bad"}, MarkConflict},
		{Need{Group: GroupConflict, Status: StatusWarn, code: "mod.known-error"}, ""},
		{Need{Group: GroupList, Status: StatusWarn, code: "order.violated"}, MarkOrder},
		{Need{Group: GroupList, Status: StatusErr, code: "official.order"}, MarkOrder},
		{Need{Group: GroupList, Status: StatusWarn, code: "pkg.duplicate-active"}, MarkDuplicate},
		{Need{Group: GroupList, Status: StatusWarn, code: "mod.replaced"}, MarkReplaced},
		{Need{Group: GroupList, Status: StatusErr, code: "entry.missing"}, MarkMissing},
		{Need{Group: GroupList, Status: StatusErr, code: "mod.unloadable"}, MarkUnloadable},
		{Need{Group: GroupList, Status: StatusWarn, code: "version.unsupported"}, MarkVersion},
		{Need{Group: GroupLastRun, Status: StatusLog}, MarkLog},
		{Need{Group: GroupThisRun, Section: SectionRun, Status: StatusLog}, MarkLog},
		{Need{Group: GroupHidden, Status: StatusWarn, code: "mod.hidden"}, MarkHidden},
		{Need{Group: GroupConfirm, Status: StatusWarn}, ""},
		{Need{Group: GroupList, Section: SectionHint, Status: StatusHint, code: "memory.capacity"}, ""},
	}
	for _, c := range cases {
		if got := markOf(&c.n); got != c.want {
			t.Errorf("group %d code %q: mark %q, want %q", c.n.Group, c.n.code, got, c.want)
		}
	}

	// the reasons carry it, on shared and on a row's own reasons alike
	n := &Needs{Items: []Need{
		{Group: GroupDeps, Counted: true, Status: StatusErr, Mods: []string{"a", "dep"}, code: "dep.missing"},
		{Group: GroupList, Counted: true, Status: StatusWarn, Fold: true, Mods: []string{"a", "b"}, code: "version.unsupported"},
		{Group: GroupConflict, Status: StatusWarn, Counted: true, Fold: true, Mods: []string{"b"}, code: "combo.known-bad",
			rowReasons: map[string]Reason{"b": {Text: "own"}}},
	}}
	indexNeeds(n)
	if rs := n.Reasons["a"]; len(rs) != 2 || rs[0].Mark != MarkDep || rs[1].Mark != MarkVersion || rs[1].Status != StatusVersion {
		t.Fatalf("a's reasons: %+v", rs)
	}
	if rs := n.Reasons["b"]; len(rs) != 2 || rs[0].Mark != MarkConflict || rs[0].Text != "own" {
		t.Fatalf("b's reasons: %+v", rs)
	}
}

// 16 §7 row marks: a list entry that is not installed is marked as such on its row (the
// reasons keyed by its pkg: reference).
func TestRule16RowMarkMissingEntry(t *testing.T) {
	t.Parallel()
	e, st := linkFixture(t)
	ps := &app.ProblemSet{List: []*app.Problem{{Finding: &finding.Finding{Code: "entry.missing", Severity: finding.Warning, Key: "gone.one",
		Subjects: []string{"pkg:gone.one"}}}}}
	n := BuildNeeds(e.App, st, ps)
	if rs := n.Reasons["pkg:gone.one"]; len(rs) != 1 || rs[0].Mark != MarkMissing {
		t.Fatalf("missing entry's reasons: %+v", rs)
	}
}

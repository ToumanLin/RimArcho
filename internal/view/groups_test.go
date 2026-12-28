package view_test

import (
	"fmt"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 07 §2.6: the board tells the window each Enabled row's group and which rows no group can
// hold; disabling a group whole and enabling its Mods again brings them back into it; every
// group edit is one named undo step.
func TestRule07GroupsBoard(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	active := []string{"ludeon.rimworld"}
	for i, n := range []string{"a", "b", "c"} {
		e.AddWorkshop(fmt.Sprint(3000000000+i), testkit.Sample("t."+n, n))
		active = append(active, "t."+n)
	}
	e.WriteModsConfig("1.6.4543 rev1", active...)
	e.MustRun("scan")
	board := func() (*view.Board, view.BoardGroups) {
		t.Helper()
		b, err := view.BuildBoard(e.App)
		if err != nil {
			t.Fatal(err)
		}
		return b, *b.Groups
	}
	b, g := board()
	if g.List != nil || g.Of != nil || fmt.Sprint(g.Fixed) != "[0]" || g.Plan == 0 {
		t.Fatalf("without groups: %+v", g)
	}
	st := b.St
	obj := view.ObjectOf(st, []string{st.List[1].Instance, st.List[2].Instance})
	ok := func(r *view.Result, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return r.Text
	}
	if _, err := view.NewGroup(e.App, " ", obj, 0); err == nil || err.Error() != "A group needs a name" {
		t.Fatalf("no name: %v", err)
	}
	if got := ok(view.NewGroup(e.App, "Pair", obj, 0)); got != "Put 2 mods in “Pair”" {
		t.Fatal(got)
	}
	if _, g = board(); fmt.Sprint(g.Of) != "[0 1 1 0]" || g.List[0].Name != "Pair" {
		t.Fatalf("%+v", g)
	}
	ok(view.LockGroup(e.App, 1, true))
	ok(view.RenameGroup(e.App, 1, "Two"))
	ok(view.MoveGroup(e.App, 1, 3, 0))
	if _, g = board(); fmt.Sprint(g.Of) != "[0 0 1 1]" || !g.List[0].Lock {
		t.Fatalf("moved whole: %+v", g)
	}
	if got := ok(view.DisableGroup(e.App, 1)); got != "Disabled “Two”: 2 mods" {
		t.Fatal(got)
	}
	if _, err := view.DisableGroup(e.App, 1); err == nil {
		t.Fatal("disabled an empty group")
	}
	if _, g = board(); fmt.Sprint(g.Of) != "[0 0]" || len(g.List) != 1 {
		t.Fatalf("all disabled: %+v", g)
	}
	ok(view.Toggle(e.App, view.Inactive, obj))
	if _, g = board(); fmt.Sprint(g.Of) != "[0 0 1 1]" {
		t.Fatalf("enabled again: %+v", g)
	}
	ok(view.DisableGroup(e.App, 1))
	ok(view.Place(e.App, view.Inactive, obj, 3))
	if _, g = board(); fmt.Sprint(g.Of) != "[0 0 1 1]" {
		t.Fatalf("placed again: %+v", g)
	}
	ok(view.Ungroup(e.App, 1))
	if _, g = board(); g.List != nil {
		t.Fatalf("ungrouped: %+v", g)
	}
	if _, code := e.Run("history"); code != 0 {
		t.Fatal("no history")
	}
}

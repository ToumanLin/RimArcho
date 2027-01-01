package app_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// groupEnv has Core and the Mods named, installed and enabled in that order. b2 loads after
// a2 where the test asks for it by "b2>a2".
func groupEnv(t *testing.T, names ...string) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	e.AddEnv(false)
	active := []string{"ludeon.rimworld"}
	for i, n := range names {
		n, after, _ := strings.Cut(n, ">")
		m := testkit.Sample("t."+n, n)
		if after != "" {
			m.LoadAfter = []string{"t." + after}
		}
		e.AddWorkshop(fmt.Sprint(3000000000+i), m)
		active = append(active, "t."+n)
	}
	e.WriteModsConfig("1.6.4543 rev1", active...)
	e.MustRun("scan")
	if _, err := e.App.Loadout(); err != nil {
		t.Fatal(err)
	}
	return e
}

func state(t *testing.T, e *testkit.Env) *app.LoadoutState {
	t.Helper()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func modRefs(t *testing.T, e *testkit.Env, names ...string) []string {
	t.Helper()
	st := state(t, e)
	var out []string
	for _, n := range names {
		for _, m := range st.Ix.Mods {
			if m.PackageID == "t."+n {
				out = append(out, m.ID)
			}
		}
	}
	if len(out) != len(names) {
		t.Fatalf("%v: found %d", names, len(out))
	}
	return out
}

// shown writes the list as it shows: "a [B: b1 [S: s1] b2] c", without Core; a Mod outside
// its group has the group's name behind it, "x(B)".
func shown(st *app.LoadoutState) string {
	pl := st.Place()
	var b strings.Builder
	depth := 0
	to := func(d int) {
		for ; depth > d; depth-- {
			b.WriteString("]")
		}
	}
	for _, r := range st.Groups.Rows(pl) {
		to(r.Depth)
		if b.Len() > 0 {
			b.WriteString(" ")
		}
		if r.Group != 0 {
			b.WriteString("[" + st.Groups.ByID(r.Group).Name + ":")
			depth++
			continue
		}
		e := st.List[r.Entry]
		n := e.Missing
		if m := st.Ix.ByID[e.Instance]; m != nil {
			n = m.PackageID
		}
		b.WriteString(strings.TrimPrefix(n, "t."))
		if pl.Outside(r.Entry) {
			b.WriteString("(" + st.Groups.ByID(pl.Of[r.Entry]).Name + ")")
		}
	}
	to(0)
	return strings.TrimPrefix(b.String(), "ludeon.rimworld ")
}

func wantShown(t *testing.T, e *testkit.Env, want string) {
	t.Helper()
	if got := shown(state(t, e)); got != want {
		t.Fatalf("list is\n %s\nwant\n %s", got, want)
	}
}

func newGroup(t *testing.T, e *testkit.Env, name string, parent int, mods ...string) int {
	t.Helper()
	_, id, err := e.App.NewGroup(name, modRefs(t, e, mods...), parent)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func undo(t *testing.T, e *testkit.Env) {
	t.Helper()
	if _, _, err := e.App.UndoRedo(false); err != nil {
		t.Fatal(err)
	}
}

// 07 §2.6: a group is made of the Mods chosen, brought together where one of them is; it is
// undone and redone as one step, and the entries of a list say nothing about groups.
func TestRule07GroupsNew(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b", "c", "d", "e")
	id := newGroup(t, e, "One", 0, "b", "d")
	wantShown(t, e, "a [One: b d] c e")
	if s := state(t, e).WS.Entries; strings.Contains(s, "One") {
		t.Fatalf("the entries hold a group: %s", s)
	}
	newGroup(t, e, "Sub", id, "d")
	wantShown(t, e, "a [One: b [Sub: d]] c e")
	undo(t, e)
	undo(t, e)
	wantShown(t, e, "a b c d e")
	if g := state(t, e).WS.Groups; g != "" {
		t.Fatalf("groups left: %s", g)
	}
	for range 2 {
		if _, _, err := e.App.UndoRedo(true); err != nil {
			t.Fatal(err)
		}
	}
	wantShown(t, e, "a [One: b [Sub: d]] c e")
	// Core and the DLCs stay outside groups
	st := state(t, e)
	if _, _, err := e.App.NewGroup("X", []string{st.List[0].Instance}, 0); err == nil {
		t.Fatal("Core went into a group")
	}
	// two levels only
	if _, _, err := e.App.NewGroup("X", nil, st.Groups[1].ID); err == nil {
		t.Fatal("a sub-group got a sub-group")
	}
}

// 07 §2.6: a new group does not land in the middle of another one.
func TestRule07GroupsNewBesideOthers(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b", "c", "d", "e")
	newGroup(t, e, "One", 0, "b", "c", "d")
	newGroup(t, e, "Two", 0, "c", "e")
	wantShown(t, e, "a [One: b d] [Two: c e]")
}

// 07 §2.6: two groups beside each other never have one name, made or renamed; a group keeps
// its own name, also in other letters.
func TestRule07GroupsNamesDiffer(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b")
	newGroup(t, e, "Hair", 0, "a")
	id := newGroup(t, e, "hair", 0, "b")
	name := func() string { return state(t, e).Groups.ByID(id).Name }
	if name() != "hair 2" {
		t.Fatalf("a taken name: %q", name())
	}
	for _, x := range [][2]string{{"Hair", "Hair 2"}, {"HAIR 2", "HAIR 2"}, {"Beard", "Beard"}} {
		if _, err := e.App.RenameGroup(id, x[0]); err != nil && x[0] != name() {
			t.Fatal(err)
		}
		if name() != x[1] {
			t.Errorf("renamed to %q: %q, want %q", x[0], name(), x[1])
		}
	}
	// moved out beside a namesake
	in := newGroup(t, e, "Hair", id, "b")
	if _, err := e.App.MoveGroup(in, 1, 0); err != nil {
		t.Fatal(err)
	}
	if g := state(t, e).Groups.ByID(in); g.Name != "Hair 2" {
		t.Fatalf("moved beside a namesake: %q", g.Name)
	}
	// two of one name, as a list from elsewhere can have: the name alone is refused
	st := *state(t, e)
	st.Groups = st.Groups.Clone()
	st.Groups.ByID(in).Name = "Hair"
	if g, err := st.GroupBy("hair"); err == nil {
		t.Fatalf("took group %d of two named Hair", g.ID)
	}
	if g, err := st.GroupBy(fmt.Sprint(in)); err != nil || g.ID != in {
		t.Fatalf("by number: %v", err)
	}
}

// 07 §2.6: a Mod disabled and enabled again returns into its group, also when it is staged
// and put back, and a Mod with no group is not enabled into the middle of one.
func TestRule07GroupsReturn(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b", "c", "d", "e")
	newGroup(t, e, "One", 0, "b", "c")
	c := modRefs(t, e, "c")
	if _, err := e.App.Disable(c); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "a [One: b] d e")
	if _, err := e.App.Enable(c, app.Placement{}); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "a [One: b c] d e")
	if _, err := e.App.Stage(c); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.MoveBlock(modRefs(t, e, "b"), 6); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "a d e [One: b]")
	if _, err := e.App.Restore(c, app.Placement{}); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "a d e [One: b c]")
	// the whole group disabled: it stays, empty, and the Mods return into it
	both := modRefs(t, e, "b", "c")
	if _, err := e.App.Disable(both); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "a d e [One:]")
	if _, err := e.App.Enable(both, app.Placement{}); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "a d e [One: b c]")
}

// 07 §2.6: a group disabled whole and enabled again is back where it was, its Mods in their
// order, in whatever order they are enabled, together or one by one; a Mod that left before
// the rest too. What they have to load after still counts.
func TestRule07GroupsReturnInPlace(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b", "c", "d>b", "e", "f")
	id := newGroup(t, e, "One", 0, "b", "c", "d")
	newGroup(t, e, "Sub", id, "c", "d")
	const full = "a [One: b [Sub: c d]] e f"
	wantShown(t, e, full)
	enable := func(names ...string) {
		t.Helper()
		if _, err := e.App.Enable(modRefs(t, e, names...), app.Placement{}); err != nil {
			t.Fatal(err)
		}
	}
	disable := func(names ...string) {
		t.Helper()
		if _, err := e.App.Disable(modRefs(t, e, names...)); err != nil {
			t.Fatal(err)
		}
	}
	for _, off := range [][]string{{"b", "c", "d"}, {"d", "c", "b"}, {"c", "b", "d"}} {
		for _, on := range [][]string{{"b", "c", "d"}, {"d", "c", "b"}, {"c", "d", "b"}} {
			disable(off...)
			enable(on...)
			wantShown(t, e, full)
			disable(off...)
			for _, n := range on {
				enable(n)
			}
			wantShown(t, e, full)
			for _, n := range off {
				disable(n)
			}
			enable(on...)
			wantShown(t, e, full)
		}
	}
	if g := state(t, e).WS.Groups; strings.Contains(g, "prev") {
		t.Fatalf("places kept for enabled Mods: %s", g)
	}
	// the Mod above went too: the group goes where the rules put it, whole
	disable("b", "c", "d")
	disable("a")
	enable("c", "b", "d")
	if s := shown(state(t, e)); !strings.Contains(s, "[One:") || strings.Contains(s, "(") {
		t.Fatal(s)
	}
}

// 07 §2.6: a Mod with no group that is enabled goes beside a group, not into its middle,
// even when what it needs is in it.
func TestRule07GroupsEnableBeside(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b", "c", "x>b")
	x := modRefs(t, e, "x")
	if _, err := e.App.Disable(x); err != nil {
		t.Fatal(err)
	}
	newGroup(t, e, "One", 0, "b", "c")
	if _, err := e.App.Enable(x, app.Placement{}); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "a [One: b c] x")
}

// 07 §2.6: a Mod moved between two Mods of a group joins it, one moved away leaves, and one
// moved to the edge of its own group stays; the window can say which group instead.
func TestRule07GroupsMove(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b", "c", "d", "e")
	id := newGroup(t, e, "One", 0, "b", "c")
	move := func(n string, at int, group ...int) {
		t.Helper()
		if _, err := e.App.MoveBlock(modRefs(t, e, n), at, group...); err != nil {
			t.Fatal(err)
		}
	}
	move("e", 4) // Core a b | c
	wantShown(t, e, "a [One: b e c] d")
	move("b", 5) // after c
	wantShown(t, e, "a [One: e c b] d")
	move("b", 6)
	wantShown(t, e, "a [One: e c] d b")
	move("d", 5, id) // the end of the group
	wantShown(t, e, "a [One: e c d] b")
	move("d", 5, 0)
	wantShown(t, e, "a [One: e c] d b")
	if _, err := e.App.Move(modRefs(t, e, "a")[0], app.Placement{At: 3}); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "[One: e a c] d b")
}

// 07 §2.6: Mods are put into a group and taken out of it by name.
func TestRule07GroupsPut(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b", "c", "d", "e")
	id := newGroup(t, e, "One", 0, "b", "c", "d")
	sub := newGroup(t, e, "Sub", id, "c")
	put := func(g int, names ...string) {
		t.Helper()
		if _, err := e.App.PutInGroup(modRefs(t, e, names...), g); err != nil {
			t.Fatal(err)
		}
	}
	wantShown(t, e, "a [One: b [Sub: c] d] e")
	put(sub, "e", "a")
	wantShown(t, e, "[One: b [Sub: c a e] d]")
	put(0, "c", "b")
	wantShown(t, e, "[One: [Sub: a e] d] b c")
	put(id, "a")
	wantShown(t, e, "[One: [Sub: e] d a] b c")
	put(0, "e")
	wantShown(t, e, "[One: d a [Sub:]] e b c")
	put(sub, "c")
	wantShown(t, e, "[One: d a [Sub: c]] e b")
}

// 07 §2.6: a group moves whole; it goes into another top group and out again, and never
// into the middle of one it does not belong to; a group with groups inside stays a top one.
func TestRule07GroupsMoveGroup(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b", "c", "d", "e", "f")
	one := newGroup(t, e, "One", 0, "a", "b", "c")
	two := newGroup(t, e, "Two", 0, "d", "e")
	move := func(id, at, parent int) {
		t.Helper()
		if _, err := e.App.MoveGroup(id, at, parent); err != nil {
			t.Fatal(err)
		}
	}
	move(two, 3, 0) // between a and b
	wantShown(t, e, "[Two: d e] [One: a b c] f")
	move(two, 99, 0)
	wantShown(t, e, "[One: a b c] f [Two: d e]")
	move(two, 3, one)
	wantShown(t, e, "[One: a [Two: d e] b c] f")
	if _, err := e.App.MoveGroup(one, 1, two); err == nil {
		t.Fatal("a group went into its own sub-group")
	}
	move(two, 99, 0)
	wantShown(t, e, "[One: a b c] f [Two: d e]")
}

// 07 §2.6: taking a group apart keeps every Mod and its place; a sub-group's Mods are then its
// parent's, and a parent's sub-groups groups of their own.
func TestRule07GroupsUngroup(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b", "c", "d")
	one := newGroup(t, e, "One", 0, "a", "b", "c")
	sub := newGroup(t, e, "Sub", one, "b")
	if _, err := e.App.Ungroup(sub); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "[One: a b c] d")
	undo(t, e)
	if _, err := e.App.Ungroup(one); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "a [Sub: b] c d")
}

// 07 §2.6, 08 §1.8: a sort keeps the groups; the Mod that cannot stay in its group is
// recorded with what forces it out, and going back in is one put. Sorting one group moves
// nothing else, and a locked group is left as it is.
func TestRule07GroupsSort(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "p>b1", "a1", "b1>a1", "b2>a2", "a2")
	a := newGroup(t, e, "A", 0, "a1", "a2", "p")
	newGroup(t, e, "B", 0, "b1", "b2")
	if _, err := e.App.Sort(false); err != nil {
		t.Fatal(err)
	}
	st := state(t, e)
	if got := shown(st); got != "[A: a1 a2] [B: b1 b2] p(A)" {
		t.Fatalf("sorted: %s", got)
	}
	if _, m := st.Groups.Of("t.p"); m.Why != "t.b1" || m.Before {
		t.Fatalf("p is outside because of %+v", m)
	}
	// Sorting again changes nothing, so it is no step
	step := e.App.Store.LastStepID(st.Plan.ID, "undo")
	if _, err := e.App.Sort(false); err != nil {
		t.Fatal(err)
	}
	if n := e.App.Store.LastStepID(st.Plan.ID, "undo"); n != step {
		t.Fatal("the second sort is a step")
	}
	if _, err := e.App.LockGroup(a, true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.SortGroup(a); err == nil {
		t.Fatal("a locked group was sorted")
	}
	if _, err := e.App.MoveBlock(modRefs(t, e, "a2"), 2); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.Sort(false); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "[A: a2 a1] [B: b1 b2] p(A)")
}

// 07 §2.6: a save with other groups than the newest version's records a version, and going
// back to a version brings its groups; ModsConfig.xml is the same with groups as without.
func TestRule07GroupsVersions(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b", "c")
	if _, err := e.App.Save(false); err != nil {
		t.Fatal(err)
	}
	plain, n := e.ReadModsConfig(), state(t, e).Latest.N
	newGroup(t, e, "One", 0, "a", "b")
	if len(state(t, e).Changes()) != 0 {
		t.Fatal("groups count as a change of the list")
	}
	r, err := e.App.Save(false)
	if err != nil || r.Version != n+1 {
		t.Fatalf("version %d, %v", r.Version, err)
	}
	if got := e.ReadModsConfig(); got != plain {
		t.Fatalf("ModsConfig.xml changed:\n%s\n%s", plain, got)
	}
	if _, _, err := e.App.Checkout(fmt.Sprintf("v%d", n)); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "a b c")
	if _, _, err := e.App.Checkout(fmt.Sprintf("v%d", n+1)); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "[One: a b] c")
}

// 07 §2.6, §3.3: a version comes back with its own groups: a Mod of it that stands where
// another Mod is now does not join that Mod's group.
func TestRule07GroupsVersionAsItWas(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b")
	newGroup(t, e, "One", 0, "a")
	e.MustRun("disable", "pkg:t.a")
	r, err := e.App.Save(false)
	if err != nil {
		t.Fatal(err)
	}
	e.MustRun("enable", "pkg:t.a")
	e.MustRun("disable", "pkg:t.b")
	wantShown(t, e, "[One: a]")
	if _, _, err := e.App.Checkout(fmt.Sprintf("v%d", r.Version)); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "b [One:]")
	e.MustRun("enable", "pkg:t.a")
	if x, _ := state(t, e).Groups.Of("t.a"); x == nil || x.Name != "One" {
		t.Fatalf("a is not in its group again: %+v", state(t, e).Groups)
	}
}

// 07 §2.6, §4.3: taking in an outside change of ModsConfig.xml keeps the groups; a Mod it
// removed is in its group again when it comes back.
func TestRule07GroupsOutsideChange(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b", "c", "d")
	newGroup(t, e, "One", 0, "b", "c")
	if _, err := e.App.Save(false); err != nil {
		t.Fatal(err)
	}
	e.Advance(1e10)
	e.WriteModsConfig("1.6.4543 rev1", "ludeon.rimworld", "t.d", "t.a", "t.b")
	wantShown(t, e, "d a [One: b]")
	if _, err := e.App.Enable(modRefs(t, e, "c"), app.Placement{}); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "d a [One: b c]")
}

// 07 §2.6, §7.3: a copy of a list and a RimArcho list carry the groups, without what a sort
// recorded; a list without groups exports no field for them, and other formats leave the
// list's own groups alone.
func TestRule07GroupsShared(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b", "c", "d")
	plain, err := e.App.ExportLoadout(app.FormatArcho)
	if err != nil || strings.Contains(string(plain), "groups") {
		t.Fatalf("%v\n%s", err, plain)
	}
	one := newGroup(t, e, "One", 0, "b", "c", "d")
	newGroup(t, e, "Sub", one, "c")
	newGroup(t, e, "Empty", 0)
	b, err := e.App.ExportLoadout(app.FormatArcho)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "Empty") {
		t.Fatal("an empty group was exported")
	}
	il, err := app.ParseList(b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.NewPlan("copy", "current"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.NewPlanFromImport("shared", il, ""); err != nil {
		t.Fatal(err)
	}
	want := shown(state(t, e))
	for _, x := range []struct{ plan, want string }{{"copy", want}, {"shared", strings.TrimSuffix(want, " [Empty:]")}} {
		if _, err := e.App.UsePlan(x.plan); err != nil {
			t.Fatal(err)
		}
		wantShown(t, e, x.want)
	}
	// a plain list keeps the groups of the Mods it has
	f := filepath.Join(t.TempDir(), "l.txt")
	e.WriteFile(f, "ludeon.rimworld\nt.c\nt.a\n")
	if _, _, err := e.App.ImportLoadout(f); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "[One: [Sub: c]] a")
	// merging brings the added Mods' groups
	if _, err := e.App.ApplyImport(il, "x", true); err != nil {
		t.Fatal(err)
	}
	st := state(t, e)
	if x, _ := st.Groups.Of("t.d"); x == nil || x.Name != "One" || len(st.Groups) != 2 {
		t.Fatalf("merged: %s", shown(st))
	}
}

package app_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// The shortest sequences of bugs that TestRandomListOps (internal/view) found.

// twiceEnv enables Core, t.a, t.b and t.c; a is only in SteamCMD's folder, which the game does
// not read, so the list names it without a copy ("t.a?"); b and c are Workshop items, b also in
// SteamCMD's folder.
func twiceEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.SteamCMD, "3000000000"), testkit.Sample("t.a", "a"))
	e.WriteMod(filepath.Join(e.SteamCMD, "3000000001"), testkit.Sample("t.b", "b"))
	e.AddWorkshop("3000000001", testkit.Sample("t.b", "b"))
	e.AddWorkshop("3000000002", testkit.Sample("t.c", "c"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "t.a", "t.b", "t.c")
	e.AddEnv(true)
	e.MustRun("scan")
	return e
}

// copyAt is the instance in a source ("steamcmd", "workshop") with a folder name.
func copyAt(t *testing.T, e *testkit.Env, source, rel string) string {
	t.Helper()
	for _, m := range state(t, e).Ix.Mods {
		if m.SourceLabel == source && m.Rel == rel {
			return m.ID
		}
	}
	t.Fatalf("no %s/%s", source, rel)
	return ""
}

// listed is the list as packages with each copy's source: "a@steamcmd", "a?" without a copy.
func listed(t *testing.T, e *testkit.Env) string {
	t.Helper()
	st := state(t, e)
	var out []string
	for _, x := range st.List {
		if m := st.Ix.ByID[x.Instance]; m != nil {
			out = append(out, strings.TrimPrefix(m.PackageID, "t.")+"@"+m.SourceLabel)
		} else {
			out = append(out, strings.TrimPrefix(x.Missing, "t.")+"?")
		}
	}
	return strings.Join(out[1:], " ")
}

func wantListed(t *testing.T, e *testkit.Env, want string) {
	t.Helper()
	if got := listed(t, e); got != want {
		t.Fatalf("list: %s, want %s", got, want)
	}
}

// 07 §2.1: a list names a package once. Enabling a Mod at a place of the player's takes the
// entry that stood for it without a copy out; the place counts in the list as it was shown.
func TestRule07EnableAtDropsMissingEntry(t *testing.T) {
	t.Parallel()
	e := twiceEnv(t)
	wantListed(t, e, "a? b@workshop c@workshop")
	if _, err := e.App.Enable([]string{copyAt(t, e, "steamcmd", "3000000000")}, app.Placement{At: 4}); err != nil {
		t.Fatal(err)
	}
	wantListed(t, e, "b@workshop a@steamcmd c@workshop")
	undo(t, e)
	wantListed(t, e, "a? b@workshop c@workshop")
}

// 07 §2.1: several Mods enabled at once bring one copy of a package, also when the first is
// one that only a save links into Mods/.
func TestRule07BatchEnableOneCopyOfAPackage(t *testing.T) {
	t.Parallel()
	e := twiceEnv(t)
	ids := []string{copyAt(t, e, "steamcmd", "3000000001"), copyAt(t, e, "workshop", "3000000001")}
	if _, err := e.App.Disable(ids); err != nil {
		t.Fatal(err)
	}
	r, err := e.App.Enable(ids, app.Placement{At: 2})
	if err != nil {
		t.Fatal(err)
	}
	wantListed(t, e, "b@steamcmd a? c@workshop")
	if len(r.LeftOut) != 1 || r.LeftOut[0].ID != ids[1] {
		t.Fatalf("left out: %+v", r.LeftOut)
	}
}

// 07 §2.2, §2.1: a staged Mod whose package another copy has in the list by now is not put back
// beside it: alone it is refused, among several it stays staged and the others go back.
func TestRule07RestoreKeepsOneCopyOfAPackage(t *testing.T) {
	t.Parallel()
	e := twiceEnv(t)
	b, c := copyAt(t, e, "workshop", "3000000001"), copyAt(t, e, "workshop", "3000000002")
	if _, err := e.App.Stage([]string{b, c}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.Enable([]string{copyAt(t, e, "steamcmd", "3000000001")}, app.Placement{}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.Restore([]string{b}, app.Placement{}); err == nil || !strings.Contains(err.Error(), "same packageId") {
		t.Fatalf("one: %v", err)
	}
	r, err := e.App.Restore(nil, app.Placement{})
	if err != nil {
		t.Fatal(err)
	}
	if got := listed(t, e); strings.Count(got, "b@") != 1 || !strings.Contains(got, "c@workshop") {
		t.Fatalf("list: %s", got)
	}
	if s := stagedNames(t, e); s != "b" || len(r.LeftOut) != 1 || r.LeftOut[0].ID != b {
		t.Fatalf("staged %q, left out %+v", s, r.LeftOut)
	}
}

// 07 §7.1: adding another list's Mods adds no second entry of a package: one the list named
// without a copy gets the copy, in its place, and another copy already enabled stays.
func TestRule07MergeNamesAPackageOnce(t *testing.T) {
	t.Parallel()
	e := twiceEnv(t)
	il := &app.ImportedList{Tokens: []string{"ludeon.rimworld", "t.c", "t.b", "t.a"}}
	if _, err := e.App.Swap(copyAt(t, e, "workshop", "3000000001"), copyAt(t, e, "steamcmd", "3000000001")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.ApplyImport(il, "x", true); err != nil {
		t.Fatal(err)
	}
	wantListed(t, e, "a@steamcmd b@steamcmd c@workshop")
}

// 07 §2.6: Mods put into a group come to it. Where their load order wants them elsewhere and
// they are more than the Mods in the group, they do not take the group with them and leave a
// Mod that was in it outside.
func TestRule07GroupsPutKeepsThoseInIt(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "b", "c", "f>b", "a", "g")
	id := newGroup(t, e, "One", 0, "a")
	if _, err := e.App.PutInGroup(modRefs(t, e, "b", "c"), id); err != nil {
		t.Fatal(err)
	}
	st := state(t, e)
	if got := shown(st); strings.Contains(got, "(") || !strings.Contains(got, "[One: a b c]") {
		t.Fatalf("list: %s", got)
	}
}

// 07 §4.3, §3.1: an outside change that leaves the list as it is shown is no undo step, also
// when a Mod's entry is read through another copy because its own is gone.
func TestRule07OutsideSameListIsNoStep(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	local := filepath.Join(e.Game, "Mods", "a")
	e.WriteMod(local, testkit.Sample("t.a", "a"))
	e.AddWorkshop("3000000000", testkit.Sample("t.a", "a"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "t.a")
	e.AddEnv(false)
	e.MustRun("scan")
	wantListed(t, e, "a@local")
	e.Move(local, filepath.Join(e.Root, "parked"))
	e.MustRun("scan")
	wantListed(t, e, "a@workshop")
	e.WriteModsConfig("1.6.4633 rev1262", "ludeon.rimworld", "t.a")
	wantListed(t, e, "a@workshop")
	st := state(t, e)
	if n := e.App.Store.StepCount(st.Plan.ID, "undo"); n != 0 {
		t.Fatalf("%d undo steps", n)
	}
	// its own copy back, the list has it again
	e.Move(filepath.Join(e.Root, "parked"), local)
	e.MustRun("scan")
	wantListed(t, e, "a@local")
}

// 07 §2.1, §2.6: switching a Mod to another copy keeps its place, also between a group and a
// Mod outside that group, which would be one block without it.
func TestRule07SwapBesideGroupKeepsPlace(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for i, n := range []string{"a", "b", "c", "d"} {
		e.AddWorkshop(fmt.Sprint(3000000000+i), testkit.Sample("t."+n, n))
	}
	e.WriteMod(filepath.Join(e.SteamCMD, "3000000003"), testkit.Sample("t.d", "d"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "t.c", "t.d", "t.a", "t.b")
	e.AddEnv(true)
	e.MustRun("scan")
	id := newGroup(t, e, "One", 0, "a", "b")
	c := copyAt(t, e, "workshop", "3000000002")
	if _, err := e.App.MoveBlock([]string{c}, 2, id); err != nil { // in the group, away from it
		t.Fatal(err)
	}
	wantShown(t, e, "c(One) d [One: a b]")
	if _, err := e.App.Swap(copyAt(t, e, "workshop", "3000000003"), copyAt(t, e, "steamcmd", "3000000003")); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "c(One) d [One: a b]")
}

// 07 §2.6: a preview changes nothing, the groups this session has in memory included: the next
// edit would store them.
func TestRule07PreviewLeavesGroups(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "p>b1", "a1", "b1>a1")
	newGroup(t, e, "A", 0, "a1", "p") // a sort puts p outside and notes why
	newGroup(t, e, "B", 0, "b1")
	before := state(t, e).Groups.Encode()
	// another process wrote, so the preview reads the list anew
	c, err := e.ChildApp()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Store.SetMeta("test", "1"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.PreviewCompleteDependencies(); err != nil {
		t.Fatal(err)
	}
	if got := state(t, e).Groups.Encode(); got != before {
		t.Fatalf("groups after a preview:\n%s\nwere\n%s", got, before)
	}
}

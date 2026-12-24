package view_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.5 (GitHub #71): the editor's "next copy" is an Enabled row's op when the Mod has
// another copy, never on Not enabled or for a Mod with one copy; ] runs it and [ goes back
// (the window's keys only: the terminal's [ ] switch areas). view.Rotate keeps the
// selection on the rows: Placed is the ids as they are after it.
func TestRule16EditorRotateCopies(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("tester.lock", "Lockable"))
	e.AddWorkshop("5200", testkit.Sample("tester.idle", "Idle"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lock", "tester.idle")
	e.AddEnv(false)
	e.MustRun("scan")
	ix, _ := e.App.Index()
	var up, idle string
	for _, m := range ix.Mods {
		switch {
		case m.Name == "Lockable" && m.Kind == source.Workshop:
			up = m.ID
		case m.Name == "Idle":
			idle = m.ID
		}
	}
	e.MustRun("pin", ix.Ref(up), "--no-swap", "--name", "one")
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	var cp string
	for _, i := range lineageNamed(t, lib, "Lockable").Instances {
		if i.Mod != nil && i.Mod.ID != up {
			cp = i.Mod.ID
		}
	}
	if ops := view.RowOps(lib, up, view.Active); !slices.Contains(ops, view.OpRotate) {
		t.Fatalf("Enabled, two copies: %v", ops)
	}
	if ops := view.RowOps(lib, cp, view.Inactive); slices.Contains(ops, view.OpRotate) {
		t.Fatalf("Not enabled has no next copy: %v", ops)
	}
	if ops := view.RowOps(lib, idle, view.Active); slices.Contains(ops, view.OpRotate) {
		t.Fatalf("one copy has no next copy: %v", ops)
	}
	if o := view.OpOf(view.OpRotate); o.Key != "]" || o.One {
		t.Fatalf("next copy: %+v", o)
	}
	has := func(tui bool) bool {
		return slices.ContainsFunc(view.KeyHelp(view.EditorPage, tui), func(r view.KeyRow) bool { return r.Keys == "[ ]" && strings.Contains(r.What, "copy") })
	}
	if !has(false) || has(true) {
		t.Fatal("[ ] is in the window's editor help only")
	}

	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	r, err := view.Rotate(e.App, st, []string{idle, up}, false)
	if err != nil || !r.Undo || !slices.Equal(r.Placed, []string{idle, cp}) || !strings.Contains(r.Text, "Lockable") {
		t.Fatalf("rotate: %+v %v", r, err)
	}
	st, _ = e.App.Loadout()
	if r, err := view.Rotate(e.App, st, []string{idle}, false); err != nil || r.Undo || r.Text != "No other copy to switch to" {
		t.Fatalf("nothing to switch: %+v %v", r, err)
	}
}

// 16 §2.5 (GitHub #71): the window's copy switch orders a Mod's copies (Item.CopyNo 1, 2 …)
// as the Mod library lists them and ] steps through them (app.CopyOrder), so ] moves the
// raised segment one place on; a Mod with one copy has none. Each copy carries its source
// (Item.Kind), the icon of its segment.
func TestRule16CopySwitchOrder(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("tester.lock", "Lockable"))
	e.AddWorkshop("5200", testkit.Sample("tester.idle", "Idle"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lock", "tester.idle")
	e.AddEnv(false)
	e.MustRun("scan")
	ix, _ := e.App.Index()
	var up string
	for _, m := range ix.Mods {
		if m.Name == "Lockable" && m.Kind == source.Workshop {
			up = m.ID
		}
	}
	e.MustRun("pin", ix.Ref(up), "--no-swap", "--name", "one")
	e.MustRun("pin", ix.Ref(up), "--no-swap", "--name", "two")
	ix, _ = e.App.Index()
	var lineage string
	for _, m := range ix.Mods {
		if m.ID == up {
			lineage = m.LineageID
		}
	}
	order := map[string]int{}
	lib0, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range lineageNamed(t, lib0, "Lockable").Instances {
		order[i.Mod.ID] = len(order) + 1
	}
	if len(order) != 3 {
		t.Fatalf("copies: %v", order)
	}
	inList := func() view.Item {
		b, err := view.BuildBoard(e.App)
		if err != nil {
			t.Fatal(err)
		}
		seen := 0
		var on view.Item
		for k, col := range b.Cols {
			for _, it := range col {
				if it.Lineage == lineage {
					seen++
					if it.CopyCount != 3 || it.CopyNo != order[it.ID] {
						t.Fatalf("%s: copy %d of %d, want %d of 3", it.ID, it.CopyNo, it.CopyCount, order[it.ID])
					}
					if k == 1 {
						on = it
					}
				} else if it.ID != "" && it.CopyNo != 0 {
					t.Fatalf("%s has one copy but CopyNo %d", it.ID, it.CopyNo)
				}
			}
		}
		if seen != 3 {
			t.Fatalf("%d of the 3 copies on the board", seen)
		}
		return on
	}
	before := inList()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := view.Rotate(e.App, st, []string{before.ID}, false); err != nil {
		t.Fatal(err)
	}
	if after := inList(); after.CopyNo != before.CopyNo%3+1 {
		t.Fatalf("] went from copy %d to %d", before.CopyNo, after.CopyNo)
	}
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	for _, col := range b.Cols {
		for _, it := range col {
			if it.Lineage == lineage && (it.ID == up) != (it.Kind == "workshop") {
				t.Fatalf("copy %s: kind %q", it.ID, it.Kind)
			}
		}
	}
}

// The status line after ] tells a Mod's SteamCMD copy from its Steam copy (VM round 13: both
// were "Workshop").
func TestCopyNameTellsSteamCMDFromSteam(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("tester.two", "Two"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.two")
	e.AddEnv(true)
	e.WriteMod(filepath.Join(e.SteamCMD, "5100"), testkit.Sample("tester.two", "Two"))
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, m := range st.Ix.Mods {
		if m.PackageID == "tester.two" && m.Kind == source.Workshop {
			r, err := view.Rotate(e.App, st, []string{m.ID}, false)
			if err != nil {
				t.Fatal(err)
			}
			said = append(said, r.Text)
		}
	}
	if len(said) != 1 || !strings.Contains(said[0], "Two (SteamCMD)") {
		t.Fatalf("after ]: %q", said)
	}
}

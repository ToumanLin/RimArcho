package view_test

import (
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

// 16 §2.5 (GitHub #71): the window's copy switch numbers a Mod's copies (Item.CopyNo 1, 2 …)
// in the order the Mod library lists them and ] steps through them (app.CopyOrder), so ] moves the
// raised segment one place right; a Mod with one copy has none. The Mod library's copy rows
// carry each copy's source (LibInstRow.Kind), which names its segment.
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
	lib, _ := e.App.Library()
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
	page, err := view.BuildLibrary(lib, "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range page.Rows {
		if r.Name != "Lockable" {
			continue
		}
		if len(r.Insts) != 3 {
			t.Fatalf("library copies: %+v", r.Insts)
		}
		for _, i := range r.Insts {
			if want := "copy"; i.ID == up && i.Kind != "workshop" || i.ID != up && i.Kind != want {
				t.Fatalf("copy %s: kind %q", i.ID, i.Kind)
			}
		}
		return
	}
	t.Fatal("no Lockable row in the library")
}

package view_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.5 (GitHub #71): "Enable Workshop copies" / "Enable local copies" on several rows of
// Disabled enables the copies the window picked in one undo step; the status line counts the
// Mods enabled with such a copy and those that have none and use the one they have. The menu
// has both only for several rows, so no single copy offers them. CopyCellsOf gives a copy the
// Mod library's own cells for Disabled's columns, and official content, which the library
// leaves out, what its About.xml says.
func TestRule16EnableCopies(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("tester.lock", "Lockable"))
	e.AddWorkshop("5200", testkit.Sample("tester.idle", "Idle"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	ix, _ := e.App.Index()
	ids := map[string]string{}
	for _, m := range ix.Mods {
		ids[m.Name] = m.ID
	}
	up, idle := ids["Lockable"], ids["Idle"]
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
	if ops := view.RowOps(lib, up, view.Inactive); slices.Contains(ops, view.OpEnableWorkshop) || slices.Contains(ops, view.OpEnableLocal) {
		t.Fatalf("one row: %v", ops)
	}

	core := ""
	for _, m := range ix.Mods {
		if m.PackageID == "ludeon.rimworld" {
			core = m.ID
		}
	}
	cells := view.CopyCellsOf(lib, []string{cp, idle, core})
	p, err := view.BuildLibrary(lib, "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range p.Rows {
		for _, i := range r.Insts {
			if c, ok := cells.Cells[i.ID]; ok && (c.Size != i.Size || c.Version != i.Version || c.Source != i.Source || c.Package != i.Package) {
				t.Errorf("%s: cells %+v, the library's %+v", i.ID, c, i.LibCells)
			}
		}
	}
	if len(cells.Cells) != 3 || cells.Most == 0 || cells.Cells[core].Package == "" || cells.Cells[core].Source == "" {
		t.Errorf("cells: %+v", cells)
	}

	undo := func() {
		t.Helper()
		e.MustRun("undo")
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		if len(view.Positions(st, []string{up, cp, idle})) != 0 {
			t.Fatal("one undo takes all of them out again")
		}
	}
	for _, c := range []struct {
		kind, lock, text string
	}{
		{"local", cp, "Enabled 1 mod with the local copy · no local copy for 1: used the copy there is"},
		{"workshop", up, "Enabled 2 mods with the Workshop copy"},
	} {
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		r, err := view.EnableCopies(e.App, st, c.kind, []string{c.lock, idle})
		if err != nil {
			t.Fatal(err)
		}
		if r.Text != c.text || !slices.Equal(r.Placed, []string{c.lock, idle}) {
			t.Errorf("%s: %q %v", c.kind, r.Text, r.Placed)
		}
		st, _ = e.App.Loadout()
		if len(view.Positions(st, []string{c.lock, idle})) != 2 {
			t.Errorf("%s: not both enabled", c.kind)
		}
		undo()
	}
	// a copy left out (its package is enabled already) is said as every batch enable says it
	e.MustRun("enable", ix.Ref(up))
	st, _ := e.App.Loadout()
	r, err := view.EnableCopies(e.App, st, "workshop", []string{cp, idle})
	if err != nil || !strings.Contains(r.Text, "left out") || !slices.Equal(r.Placed, []string{idle}) {
		t.Errorf("left out: %+v %v", r, err)
	}
}

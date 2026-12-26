package view_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16ModOptionsOp: 16 §2.5, §2.9 (GitHub #112): the row menus of the editor and of the
// Mod library have Mod options for a copy whose stored settings the page shows, and nothing
// for one without: a Config file under the folder the game sees it under, enabled or not, or,
// while it is in the list, a HugsLib pack (the page has no row for a pack of a Mod outside it).
func TestRule16ModOptionsOp(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.file", "File"))
	e.AddWorkshop("1002", testkit.Sample("tester.none", "None"))
	e.AddWorkshop("1003", testkit.Sample("tester.pack", "Pack"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Off"), testkit.Sample("tester.off", "Off"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "OffPack"), testkit.Sample("tester.offpack", "OffPack"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.file", "tester.none", "tester.pack")
	e.AddEnv(false)
	e.MustRun("scan")
	xml := `<SettingsBlock><ModSettings Class="X"><on>True</on></ModSettings></SettingsBlock>`
	e.WriteFile(filepath.Join(e.UserData, "Config", "Mod_1001_FileMod.xml"), xml)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Mod_Off_OffMod.xml"), xml)
	e.WriteFile(filepath.Join(e.UserData, "HugsLib", "ModSettings.xml"), `<settings><tester.pack><on>True</on></tester.pack><tester.offpack><on>True</on></tester.offpack></settings>`)
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"File": true, "None": false, "Pack": true, "Off": true, "OffPack": false}
	for _, l := range lib.Lineages {
		for _, i := range l.Instances {
			w, known := want[i.Mod.Name]
			if !known {
				continue
			}
			delete(want, i.Mod.Name)
			col := view.Inactive
			if i.InPlan {
				col = view.Active
			}
			for page, ops := range map[string][]string{"library": view.CopyOps(lib, l, i, view.LibraryPage), "editor": view.RowOps(lib, i.Mod.ID, col)} {
				if got := slices.Contains(ops, view.OpOptions); got != w {
					t.Errorf("%s, %s: Mod options %v, want %v", page, i.Mod.Name, got, w)
				}
			}
			// one copy's library, which the menu reads, says the same
			one, err := e.App.LibraryFor(i.Mod.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got := slices.Contains(view.RowOps(one, i.Mod.ID, col), view.OpOptions); got != w {
				t.Errorf("menu, %s: Mod options %v, want %v", i.Mod.Name, got, w)
			}
		}
	}
	if len(want) > 0 {
		t.Errorf("not in the library: %v", want)
	}
	if o := view.OpOf(view.OpOptions); o.Group != 3 || !o.One || o.Confirm {
		t.Errorf("op: %+v", o)
	}
}

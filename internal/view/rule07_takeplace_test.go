package view

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §2.1, 16 §2.5: enabling a Mod (space, a double-click, a drop) while another Mod with its
// package ID is enabled puts it in that one's place, in one undo step, and says so: the game
// loads only one of the two. Before, the row went to Enabled and back with an English line
// naming a command (player report 2026-12-30).
func TestRule07EnableTakesPlaceOfSamePackage(t *testing.T) {
	SetLang("en")
	for _, how := range []string{"toggle", "drop", "drop with groups", "staged"} {
		t.Run(how, func(t *testing.T) {
			e := testkit.New(t)
			e.AddWorkshop("3491552121", testkit.Mod{PackageID: "tester.legoff", Name: "Leg Off", Supported: []string{"1.6"}})
			e.AddWorkshop("3852896621", testkit.Mod{PackageID: "tester.legoff", Name: "Leg Fork", Supported: []string{"1.6"}})
			e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.legoff")
			e.AddEnv(false)
			e.MustRun("scan")
			st, err := e.App.Loadout()
			if err != nil {
				t.Fatal(err)
			}
			// two Workshop items; the list names the one the game does not load
			in, out := "", ""
			for _, m := range st.Ix.Mods {
				if m.PackageID == "tester.legoff" {
					if st.List.Index(m.ID) >= 0 {
						out = m.ID
					} else {
						in = m.ID
					}
				}
			}
			if in == "" || out == "" || st.Ix.ByID[in].LineageID == st.Ix.ByID[out].LineageID {
				t.Fatalf("want two Mods, one enabled: %q %q", in, out)
			}
			// the row of the one the game ignores names the step that helps
			if want := "Unsubscribe from Workshop " + st.Ix.ByID[out].WorkshopID(); UnloadableNext(st, st.Ix.ByID[in]) != want {
				t.Errorf("next %q, want %q", UnloadableNext(st, st.Ix.ByID[in]), want)
			}
			if _, err := e.App.Swap(st.Ix.Ref(out), st.Ix.Ref(in)); err != nil {
				t.Fatal(err)
			}
			if st, err = e.App.Loadout(); err != nil {
				t.Fatal(err)
			}
			at, n := st.List.Index(in), len(st.List)
			o := ObjectOf(st, []string{out})
			var r *Result
			if how == "toggle" {
				r, err = Toggle(e.App, Inactive, o)
			} else if how == "drop with groups" {
				r, err = PlaceIn(e.App, Inactive, o, 1, 0)
			} else if how == "staged" {
				if _, err = e.App.Stage(o.Refs); err == nil {
					r, err = Toggle(e.App, Staging, o)
				}
			} else {
				r, err = Place(e.App, Inactive, o, 1)
			}
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(r.Text, "Replaced ") || !strings.Contains(r.Text, "(same package id)") {
				t.Errorf("text %q", r.Text)
			}
			if st, err = e.App.Loadout(); err != nil {
				t.Fatal(err)
			}
			if st.List.Index(out) != at || st.List.Index(in) >= 0 || len(st.List) != n {
				t.Fatalf("list %+v: want %s at %d in place of %s", st.List, out, at, in)
			}
			if _, _, err := e.App.UndoRedo(false); err != nil {
				t.Fatal(err)
			}
			if st, _ = e.App.Loadout(); st.List.Index(in) != at || st.List.Index(out) >= 0 {
				t.Fatalf("one undo did not take it back: %+v", st.List)
			}
		})
	}
}

// 07 §2.1: enabling a Mod with space or a double-click puts it at the entry that stood for it
// without a copy, in one step: the list names a package once (TestRandomListOps found the Mod
// at the end and its entry still there).
func TestRule07ToggleTakesMissingPlace(t *testing.T) {
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.SteamCMD, "3000000000"), testkit.Sample("t.a", "a"))
	e.AddWorkshop("3000000001", testkit.Sample("t.b", "b"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "t.a", "t.b")
	e.AddEnv(true)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if st.List[1].Missing != "t.a" {
		t.Fatalf("list %+v", st.List)
	}
	id := ""
	for _, m := range st.Ix.Mods {
		if m.PackageID == "t.a" {
			id = m.ID
		}
	}
	if _, err := Toggle(e.App, Inactive, ObjectOf(st, []string{id})); err != nil {
		t.Fatal(err)
	}
	if st, err = e.App.Loadout(); err != nil {
		t.Fatal(err)
	}
	if len(st.List) != 3 || st.List.Index(id) != 1 {
		t.Fatalf("list %+v: want %s in place of its entry", st.List, id)
	}
}

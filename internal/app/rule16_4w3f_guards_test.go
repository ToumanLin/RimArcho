package app_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §6.1 (5): sorting's missingMods has one entry per packageId, however many list entries
// name it (case and the _steam suffix aside).
func TestRule164W3FMissingModsDedupByPackage(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	il := &app.ImportedList{Tokens: []string{"tester.dup", "TESTER.DUP_STEAM", "tester.other"}}
	if _, err := e.App.ApplyImport(il, "rule164w3fBdup", false); err != nil {
		t.Fatal(err)
	}
	r, err := e.App.Sort(false)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, m := range r.MissingMods {
		if m.PackageID == "tester.dup" {
			n++
		}
	}
	if n != 1 || len(r.MissingMods) != 2 {
		t.Fatalf("missing mods %+v", r.MissingMods)
	}
}

// 16 §6.1 (16): the replace step rejects a chain (A's replacement is itself replaced in the
// same step) and leaves the list unchanged.
func TestRule164W3FReplaceRejectsChains(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	for _, m := range []testkit.Mod{{PackageID: "tester.a", Name: "A"}, {PackageID: "tester.b", Name: "B"}, {PackageID: "tester.c", Name: "C"}} {
		e.WriteMod(filepath.Join(e.Game, "Mods", m.Name), m)
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a", "tester.b")
	e.WriteFile(filepath.Join(e.Home, "cache", "replacements.json.gz"), `{"rules":[
 {"oldPackageId":"tester.a","newPackageId":"tester.b","newName":"B"},
 {"oldPackageId":"tester.b","newPackageId":"tester.c","newName":"C"}]}`)
	scanNow(t, e)
	before, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.ReplaceRecommended([]string{"pkg:tester.a", "pkg:tester.b"}); err == nil {
		t.Fatal("a replacement chain was accepted")
	}
	after, _ := e.App.Loadout()
	if !after.List.Equal(before.List) {
		t.Fatalf("the refused step changed the list: %v", after.List)
	}
}

// 16 §6.1 (6): a recommended replacement the game cannot load is offered with
// canReplace=false and a blockedReason, never as a working swap.
func TestRule164W3FUnloadableReplacementIsBlocked(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Old"), testkit.Mod{PackageID: "tester.old", Name: "Old"})
	ws := e.AddWorkshop("8001", testkit.Mod{PackageID: "tester.new", Name: "New"})
	e.Move(filepath.Join(ws, "About", "About.xml"), filepath.Join(ws, "About", "About.xml.disabled"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.old")
	e.WriteFile(filepath.Join(e.Home, "cache", "replacements.json.gz"),
		`{"rules":[{"oldPackageId":"tester.old","newPackageId":"tester.new","newName":"New","newWorkshopId":"8001"}]}`)
	scanNow(t, e)
	r, err := e.App.Sort(false)
	if err != nil || len(r.Replacements) != 1 {
		t.Fatalf("sort: %+v %v", r, err)
	}
	if s := r.Replacements[0]; s.CanReplace || s.BlockedReason == "" {
		t.Fatalf("unloadable replacement offered as a swap: %+v", s)
	}
}

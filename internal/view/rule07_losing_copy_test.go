package view

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule07LosingCopyNamesTheFolderThatLoads: when the list keeps the copy of a Mod that
// loses to another copy of the same Mod (one lineage) in the game's Mods folder, Can it run
// calls them copies, never "not the same Mod" (that is for two different Mods with one
// package id, 07 §2.1, 05 §4.3): its line and its small text name the folder whose copy the
// game loads, and its button uses that copy. No disable (it would disable both).
func TestRule07LosingCopyNamesTheFolderThatLoads(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	mod := testkit.Mod{PackageID: "vmtest.slow", Name: "VM Slow Patch", Supported: []string{"1.6", "1.7"}}
	e.WriteMod(filepath.Join(e.Game, "Mods", "VMSlowPatchCopyA"), mod)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "vmtest.slow")
	e.AddEnv(false)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var kept *store.Mod
	for _, m := range st.Ix.Mods {
		if m.Rel == "VMSlowPatchCopyA" {
			kept = m
		}
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", "VMSlowPatch"), mod)
	e.MustRun("scan")
	if st, err = e.App.Loadout(); err != nil {
		t.Fatal(err)
	}
	kept = st.Ix.ByID[kept.ID]
	c, w := app.UnloadableCause(st, kept)
	winner := st.Ix.ByID[w]
	if c != app.CauseDuplicate || winner == nil || winner.Rel != "VMSlowPatch" {
		t.Fatalf("cause %q, winner %q", c, w)
	}
	if winner.LineageID != kept.LineageID {
		t.Fatal("the two copies are not one lineage")
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var it *Need
	n := BuildNeeds(e.App, st, ps)
	for i := range n.Items {
		if n.Items[i].Kind == "mod.unloadable" {
			it = &n.Items[i]
		}
	}
	if it == nil {
		t.Fatalf("no mod.unloadable item: %+v", n.Items)
	}
	at, other := filepath.Join("Mods", "VMSlowPatch"), filepath.Join("Mods", "VMSlowPatchCopyA")
	if want := "the game loads VM Slow Patch from " + at + ", not the copy in the list"; it.Text != want {
		t.Errorf("text %q, want %q", it.Text, want)
	}
	if !strings.Contains(it.Why, at) || !strings.Contains(it.Why, other) || !strings.Contains(it.Why, "vmtest.slow") {
		t.Errorf("why %q names neither folder or the package id", it.Why)
	}
	if strings.Contains(it.Text+it.Why, "not the same Mod") {
		t.Errorf("copies called different Mods: %q / %q", it.Text, it.Why)
	}
	if len(it.Actions) == 0 {
		t.Fatal("no action")
	}
	for _, a := range it.Actions {
		if a.Kind == ActDisable {
			t.Errorf("offers disable, which disables both copies: %+v", a)
		}
	}
	use := it.Actions[0]
	if use.Kind != ActSwap || use.Label != "use the copy in "+at || len(use.Refs) != 2 || use.Refs[0] != st.Ix.Ref(kept.ID) || use.Refs[1] != st.Ix.Ref(winner.ID) {
		t.Errorf("action %+v: want a swap to the copy in %s", use, at)
	}
}

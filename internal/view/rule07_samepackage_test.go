package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §2.1, 05 §4.3: two Workshop copies with one package id (a maintained replacement that
// kept the original's id) — the list names the package id and the game loads only one
// installed copy, so the enabled copy that loses is not "disable it" (that disables both):
// Can it run says the game loads the other copy, tells the two apart by Workshop ID and game
// versions, and offers to unsubscribe the other copy (confirm first) or to use the copy the
// game loads. Sort's replacement steps warn that such a replacement needs the old copy
// unsubscribed.
func TestRule07SamePackageCopyOffersUnsubscribe(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("3491552121", testkit.Mod{PackageID: "tester.legoff", Name: "Leg Off", Supported: []string{"1.5", "1.6"}})
	e.AddWorkshop("3852896621", testkit.Mod{PackageID: "tester.legoff", Name: "Leg Off", Supported: []string{"1.5", "1.6", "1.7"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.legoff")
	e.AddEnv(false)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	// the list holds the copy the game loads; switch it to the other one, as a replacement does
	var in, out *store.Mod
	for _, m := range st.Ix.Mods {
		if m.PackageID != "tester.legoff" {
			continue
		}
		if st.List.Index(m.ID) >= 0 {
			in = m
		} else {
			out = m
		}
	}
	if in == nil || out == nil {
		t.Fatalf("copies: enabled %v, other %v", in, out)
	}
	if _, err := e.App.Swap(st.Ix.Ref(in.ID), st.Ix.Ref(out.ID)); err != nil {
		t.Fatal(err)
	}
	if st, err = e.App.Loadout(); err != nil {
		t.Fatal(err)
	}
	if c, w := app.UnloadableCause(st, st.Ix.ByID[out.ID]); c != app.CauseDuplicate || w != in.ID {
		t.Fatalf("cause %q winner %q, want duplicate won by %s", c, w, in.ID)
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
	// both named, the one that loads first, each by its Workshop ID and versions; no "copy"
	want := "the game loads Leg Off (Workshop " + in.WorkshopID() + ", for 1.5, 1.6), not Leg Off (Workshop " + out.WorkshopID() + ", for 1.5, 1.6, 1.7)"
	if it.Text != want {
		t.Errorf("text %q, want %q", it.Text, want)
	}
	if !strings.Contains(it.Why, "tester.legoff") {
		t.Errorf("why %q lacks the package id", it.Why)
	}
	for _, s := range []string{it.Text, it.Why, it.Actions[0].Label, it.Actions[1].Label, it.Actions[0].Done, it.Actions[0].Confirm} {
		if strings.Contains(strings.ToLower(s), "copy") {
			t.Errorf("%q calls a different Mod a copy", s)
		}
	}
	if len(it.Actions) < 2 {
		t.Fatalf("actions %+v", it.Actions)
	}
	un, use := it.Actions[0], it.Actions[1]
	if un.Kind != ActUnsubscribe || len(un.Refs) != 1 || un.Refs[0] != st.Ix.Ref(in.ID) || un.Confirm == "" || un.Label != "unsubscribe from Workshop "+in.WorkshopID() {
		t.Errorf("first action %+v: want unsubscribe from the winner, confirm first", un)
	}
	if use.Kind != ActSwap || len(use.Refs) != 2 || use.Refs[0] != st.Ix.Ref(out.ID) || use.Refs[1] != st.Ix.Ref(in.ID) {
		t.Errorf("second action %+v: want a swap to the winner", use)
	}
	for _, a := range it.Actions {
		if a.Kind == ActDisable {
			t.Errorf("offers disable, which disables both copies: %+v", a)
		}
	}

	// sort's replacement steps
	r := app.ReplacementSuggestion{Original: app.SortMod{PackageID: "tester.legoff", WorkshopID: "3491552121"}, Replacement: app.SortMod{PackageID: "Tester.LegOff", WorkshopID: "3852896621"}}
	if samePackageWhy(r) == "" {
		t.Error("a same-package replacement has no warning")
	}
	r.Replacement.PackageID = "tester.legoff.continued"
	if w := samePackageWhy(r); w != "" {
		t.Errorf("a new package id is warned about: %q", w)
	}
	r.Replacement.PackageID, r.Original.WorkshopID = "tester.legoff", "" // a local original: the Workshop copy gets "_steam"
	if w := samePackageWhy(r); w != "" {
		t.Errorf("a local original is warned about: %q", w)
	}
}

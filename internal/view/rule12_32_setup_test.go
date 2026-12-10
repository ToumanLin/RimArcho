package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule1232SavesPageCountsTheColony: the Saves page counts what is in the colony as the
// play review and `archo saves show --content` count it (app.SaveContentCategory.InColony):
// research not begun, bills and what a quest may bring are not counted with it. They are one
// quiet part after the rest, left out of a Mod's summary unless nothing else is there (12 §3.2).
func TestRule1232SavesPageCountsTheColony(t *testing.T) {
	defer view.SetLang("en")
	research := app.SaveContentCategory{Key: "research", Count: 3, SetUp: 2, Names: []app.SaveContentName{
		{Name: "Begun", Uses: 2}, {Name: "NotBegun", SetUp: true}, {Name: "AlsoNotBegun", SetUp: true}}}
	recipes := app.SaveContentCategory{Key: "recipes", Count: 1, SetUp: 1, Names: []app.SaveContentName{{Name: "Make_Bill", SetUp: true}}}
	needs := []app.SaveNeed{
		{Name: "Research Mod", PackageID: "tester.research", Verdict: app.NeedCare, Cats: []app.SaveContentCategory{research, recipes}},
		{Name: "Bills Mod", PackageID: "tester.bills", Verdict: app.NeedCare, Cats: []app.SaveContentCategory{recipes}},
	}
	c := view.SaveContentOf(&app.SaveContentResult{Read: true, Defs: 4, Totals: []app.SaveContentCategory{research, recipes}, Needs: needs,
		Mods: []app.SaveContentMod{{Name: "Research Mod", PackageID: "tester.research", Defs: 4, Cats: []app.SaveContentCategory{research, recipes}}}})
	if tot := c.Totals[0]; tot.Count != research.InColony() || tot.Count != 1 || tot.SetUp != 2 || tot.Label != view.T("research project") {
		t.Fatalf("totals: %+v", tot)
	}
	if names := c.Mods[0].Cats[0].Names; len(names) != 1 || names[0] != "Begun" {
		t.Fatalf("names in the colony: %v", names)
	}
	for _, lang := range []string{"zh", "en"} {
		view.SetLang(lang)
		c := view.SaveContentOf(&app.SaveContentResult{Read: true, Needs: needs})
		mods := map[string]view.SaveNeedMod{}
		for _, g := range c.Needs.Groups {
			for _, m := range g.Mods {
				mods[m.PackageID] = m
			}
		}
		r := mods["tester.research"]
		colony := view.Tf("%d %s", 1, view.T("research project"))
		quiet := view.Tf("only set up: %d", 3)
		if len(r.Parts) != 2 || r.Parts[0].Label != colony || r.Parts[0].Quiet || strings.Join(r.Parts[0].Names, ",") != "Begun" {
			t.Fatalf("%s: colony part %+v", lang, r.Parts)
		}
		if p := r.Parts[1]; !p.Quiet || p.Label != quiet || strings.Join(p.Names, ",") != "NotBegun,AlsoNotBegun,Make_Bill" || p.More != 0 {
			t.Fatalf("%s: set-up part %+v", lang, p)
		}
		if r.Sum != colony {
			t.Fatalf("%s: summary %q, want %q", lang, r.Sum, colony)
		}
		if b := mods["tester.bills"]; len(b.Parts) != 1 || !b.Parts[0].Quiet || b.Sum != view.Tf("only set up: %d", 1) {
			t.Fatalf("%s: only set up %+v", lang, b)
		}
	}
}

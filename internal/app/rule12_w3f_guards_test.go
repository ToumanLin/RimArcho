package app_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule12w3fbOwnersPlus is ownersFixture with two more enabled Mods: Teahouse, which also
// defines KurinTea, and Kurin Plus, which also defines Kurin_Race.
func rule12w3fbOwnersPlus(t *testing.T) *testkit.Env {
	e := ownersFixture(t)
	e.AddWorkshop("3000000011", testkit.Mod{PackageID: "tester.teahouse", Name: "Teahouse", Files: map[string]string{
		"Defs/Tea.xml": "<Defs><ThingDef><defName>KurinTea</defName></ThingDef></Defs>\n"}})
	e.AddWorkshop("3000000012", testkit.Mod{PackageID: "tester.kurinplus", Name: "Kurin Plus", Files: map[string]string{
		"Defs/Race.xml": "<Defs><ThingDef><defName>Kurin_Race</defName></ThingDef></Defs>\n"}})
	e.MustRun("scan")
	e.MustRun("enable", "pkg:tester.teahouse", "pkg:tester.kurinplus")
	e.MustRun("analyze")
	return e
}

func rule12w3fbOwnsOf(c *app.SaveCheck, pkg string) *app.SaveOwned {
	for _, is := range c.Issues {
		for _, m := range is.Mods {
			if m.PackageID == pkg {
				return is.Owns
			}
		}
	}
	return nil
}

// 12 §4.6: a missing Mod owns only what nothing the list loads provides: a Def another
// loaded Mod also defines is not the missing Mod's.
func TestRule12W3FBOwnsNothingTheListProvides(t *testing.T) {
	t.Parallel()
	e := rule12w3fbOwnersPlus(t)
	spec := testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.kurin", "tester.teahouse"}, Faction: "New Arrivals", Body: kurinBody}
	writeOwnersSave(t, e, "Foxes.rws", spec)
	if err := e.App.RunSavesIndex("", nil, nil); err != nil {
		t.Fatal(err)
	}
	e.MustRun("disable", "tester.kurin")
	e.RecordLaunch(e.Now().Add(-30 * time.Minute))
	o := rule12w3fbOwnsOf(checkNamed(t, e, "Foxes"), "tester.kurin")
	if o == nil || len(o.Factions) == 0 {
		t.Fatalf("disabled Kurin owns %+v", o)
	}
	for _, d := range o.Defs {
		if slices.Contains(d.Names, "KurinTea") {
			t.Fatalf("Kurin owns KurinTea, which the loaded Teahouse provides: %+v", o.Defs)
		}
	}
}

// 12 §4.6: of several Mods with rows defining a Def, the last in the save's order owns it.
func TestRule12W3FBLastDefinerInSaveOrderOwns(t *testing.T) {
	t.Parallel()
	e := rule12w3fbOwnersPlus(t)
	spec := testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.kurinplus", "tester.kurin"}, Faction: "New Arrivals", Body: kurinBody}
	writeOwnersSave(t, e, "Foxes.rws", spec)
	if err := e.App.RunSavesIndex("", nil, nil); err != nil {
		t.Fatal(err)
	}
	e.MustRun("disable", "tester.kurin", "tester.kurinplus")
	e.RecordLaunch(e.Now().Add(-30 * time.Minute))
	c := checkNamed(t, e, "Foxes")
	last, first := rule12w3fbOwnsOf(c, "tester.kurin"), rule12w3fbOwnsOf(c, "tester.kurinplus")
	if last == nil || len(last.Colonists) != 1 || last.Colonists[0].Race != "Kurin_Race" {
		t.Fatalf("Kurin, last in the save's order, owns %+v", last)
	}
	if first != nil && len(first.Colonists) > 0 {
		t.Fatalf("Kurin Plus, earlier in the save's order, owns colonists %+v", first.Colonists)
	}
}

// 12 §4.6: several Mods without facts each get, inferred, all of what nothing installed
// provides and say it may be the others', also when the save names no unknown class.
func TestRule12W3FBInferredDefsSharedAmongModsWithoutFacts(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	e.WriteSave("Hats.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.zorr", "tester.yip"}, SteamIDs: []string{"", "3000000002", "3000000008", ""},
		Faction: "New Arrivals", Body: `<maps><li><uniqueID>0</uniqueID><things>
<thing Class="ThingWithComps"><def>ZorrHat</def><id>ZorrHat1</id></thing>
</things></li></maps>`})
	if err := e.App.RunSavesIndex("", []string{"Hats"}, nil); err != nil {
		t.Fatal(err)
	}
	c := checkNamed(t, e, "Hats")
	for _, pkg := range []string{"tester.zorr", "tester.yip"} {
		o := rule12w3fbOwnsOf(c, pkg)
		if o == nil || !o.Inferred || o.Among != 1 || len(o.Defs) != 1 || !slices.Contains(o.Defs[0].Names, "ZorrHat") {
			t.Fatalf("%s owns %+v", pkg, o)
		}
	}
}

// 12 §4.7: a Mod installed but without content facts for the game version is unchecked,
// not safe.
func TestRule12W3FBNeedsNoContentFactsUnchecked(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	e.AddWorkshop("3000000013", testkit.Mod{PackageID: "tester.late", Name: "Late", Files: map[string]string{
		"Defs/L.xml": "<Defs><HairDef><defName>LateBob</defName></HairDef></Defs>\n"}})
	e.MustRun("scan") // installed after the analysis: no content facts
	mods := []string{"ludeon.rimworld", "tester.alpha", "tester.late"}
	writeOwnersSave(t, e, "Late.rws", testkit.SaveSpec{Mods: mods, Faction: "Colony"})
	s, _, err := e.App.FindSave("Late")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.App.SaveFacts(s, true); err != nil {
		t.Fatal(err)
	}
	c, err := e.App.SaveContent(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range c.Needs {
		if n.PackageID == "tester.late" {
			if n.Verdict != app.NeedUnchecked || n.Why != app.NeedWhyNoDefs {
				t.Fatalf("Late without content facts: %+v", n)
			}
			return
		}
	}
	t.Fatalf("no verdict for Late: %+v", c.Needs)
}

// 12 §4.6: OwnedDefs keeps at most OwnedDefNames Def names, the most used first.
func TestRule12W3FBOwnedDefNamesBounded(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	var b strings.Builder
	b.WriteString("<maps><li><uniqueID>0</uniqueID><things>\n")
	for i := range app.OwnedDefNames + 20 {
		fmt.Fprintf(&b, "<thing Class=\"ThingWithComps\"><def>ZorrHat%03d</def><id>ZorrHat%d</id></thing>\n", i, i)
	}
	b.WriteString("<thing Class=\"ThingWithComps\"><def>ZorrHat119</def><id>ZorrHatX</id></thing>\n</things></li></maps>")
	e.WriteSave("Hats.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.zorr"}, SteamIDs: []string{"", "3000000002", "3000000008"},
		Faction: "New Arrivals", Body: b.String()})
	if err := e.App.RunSavesIndex("", []string{"Hats"}, nil); err != nil {
		t.Fatal(err)
	}
	o := rule12w3fbOwnsOf(checkNamed(t, e, "Hats"), "tester.zorr")
	if o == nil || len(o.Defs) != 1 || o.Defs[0].Defs != app.OwnedDefNames+20 {
		t.Fatalf("zorr owns %+v", o)
	}
	if n := len(o.Defs[0].Names); n != app.OwnedDefNames || o.Defs[0].Names[0] != "ZorrHat119" {
		t.Fatalf("%d Def names kept (want %d), first %q (want the most used)", n, app.OwnedDefNames, o.Defs[0].Names[0])
	}
}

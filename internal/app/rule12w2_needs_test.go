package app_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 12 §4.7: a Mod without type facts is unchecked unless it already breaks the save; a
// requirement two of the save's Mods can meet (alternatives) binds neither; a Mod required
// by an unchecked Mod is unchecked (NeedWhyDependent).
func TestRule12NeedsCodeFactsAlternativesUncheckedRequirer(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	dll, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "ModA.dll"))
	if err != nil {
		t.Fatal(err)
	}
	key := func(n string) map[string]string {
		return map[string]string{"Defs/K.xml": "<Defs><KeyBindingDef><defName>" + n + "</defName></KeyBindingDef></Defs>\n"}
	}
	e.AddWorkshop("3000000001", testkit.Mod{PackageID: "tester.kurin", Name: "Kurin", Files: map[string]string{
		"Defs/Kurin.xml":      "<Defs><ThingDef><defName>Kurin_Race</defName><race><intelligence>Humanlike</intelligence></race></ThingDef></Defs>\n",
		"Assemblies/ModA.dll": string(dll),
	}})
	e.AddWorkshop("3000000002", testkit.Mod{PackageID: "tester.stool", Name: "Stool", Deps: []string{"tester.under"}, Files: map[string]string{
		"Defs/S.xml":          "<Defs><ThingDef><defName>Stool</defName><category>Building</category></ThingDef></Defs>\n",
		"Assemblies/ModA.dll": string(dll),
	}})
	e.AddWorkshop("3000000003", testkit.Mod{PackageID: "tester.under", Name: "Under", Files: key("UnderKey")})
	e.AddWorkshop("3000000004", testkit.Mod{PackageID: "tester.liba", Name: "LibA", Files: key("LibAKey")})
	e.AddWorkshop("3000000005", testkit.Mod{PackageID: "tester.libb", Name: "LibB", Files: key("LibBKey")})
	lean := testkit.Mod{PackageID: "tester.lean", Name: "Lean", Files: map[string]string{
		"Defs/C.xml": "<Defs><ThingDef><defName>Chair</defName><category>Building</category></ThingDef></Defs>\n",
	}}
	// Lean needs LibA, or LibB instead
	lean.Files["About/About.xml"] = `<?xml version="1.0" encoding="utf-8"?><ModMetaData><packageId>tester.lean</packageId><name>Lean</name><supportedVersions><li>1.6</li></supportedVersions>` +
		`<modDependencies><li><packageId>tester.liba</packageId><displayName>LibA</displayName><alternativePackageIds><li>tester.libb</li></alternativePackageIds></li></modDependencies></ModMetaData>`
	e.AddWorkshop("3000000006", lean)
	mods := []string{"ludeon.rimworld", "tester.under", "tester.liba", "tester.libb", "tester.kurin", "tester.stool", "tester.lean"}
	e.WriteModsConfig("1.6.4633 rev1261", mods...)
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze")
	e.RecordLaunch(e.Now().Add(-time.Hour))
	// Kurin's and Stool's assemblies have no type facts
	if _, err := e.App.Store.DB.Exec(`UPDATE content_state SET dll_set_id=NULL WHERE instance_id IN (SELECT i.id FROM instance i JOIN snapshot s ON s.id=i.current_snapshot_id WHERE s.package_id IN ('tester.kurin','tester.stool'))`); err != nil {
		t.Fatal(err)
	}
	writeOwnersSave(t, e, "Needs.rws", testkit.SaveSpec{Mods: mods, Faction: "Colony", Body: `<maps><li><uniqueID>0</uniqueID><things>
<thing Class="Pawn"><def>Kurin_Race</def><id>Kurin_Race1</id><faction>Faction_1</faction><kindDef>Colonist</kindDef><story /></thing>
<thing Class="Building"><def>Stool</def><id>Stool2</id></thing>
<thing Class="Building"><def>Chair</def><id>Chair3</id></thing>
</things></li></maps>`})
	s, _, err := e.App.FindSave("Needs")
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
	by := map[string]app.SaveNeed{}
	for _, n := range c.Needs {
		by[n.PackageID] = n
	}
	for pkg, want := range map[string]string{
		"tester.kurin": app.NeedBreaks, "tester.stool": app.NeedUnchecked, "tester.under": app.NeedUnchecked,
		"tester.lean": app.NeedLoses, "tester.liba": app.NeedSafe, "tester.libb": app.NeedSafe,
	} {
		if got := by[pkg].Verdict; got != want {
			t.Errorf("%s: %s, want %s (%+v)", pkg, got, want, by[pkg])
		}
	}
	if by["tester.stool"].Why != app.NeedWhyNoCode || by["tester.under"].Why != app.NeedWhyDependent {
		t.Errorf("why: stool %q, under %q", by["tester.stool"].Why, by["tester.under"].Why)
	}
}

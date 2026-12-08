package app_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 12 §7 SV4: a Mod with only Patches and assemblies adds nothing a save can show: the
// review counts it functional, not never seen.
func TestRule12PatchesAndAssembliesOnlyFunctional(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	dll, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "ModA.dll"))
	if err != nil {
		t.Fatal(err)
	}
	e.AddWorkshop("3000000001", testkit.Mod{PackageID: "tester.patcher", Name: "Patcher", Files: map[string]string{
		"Patches/P.xml":       `<Patch><Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="Human"]</xpath><value><description>x</description></value></Operation></Patch>`,
		"Assemblies/ModA.dll": string(dll),
	}})
	e.AddWorkshop("3000000002", testkit.Mod{PackageID: "tester.chairs", Name: "Chairs", Files: map[string]string{
		"Defs/C.xml": "<Defs><ThingDef><defName>Stool</defName><category>Building</category></ThingDef></Defs>\n"}})
	mods := []string{"ludeon.rimworld", "tester.patcher", "tester.chairs"}
	e.WriteModsConfig("1.6.4633 rev1261", mods...)
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze")
	e.RecordLaunch(e.Now().Add(-time.Hour))
	writeOwnersSave(t, e, "Fort.rws", testkit.SaveSpec{Mods: mods, Faction: "Fort", Seed: "alpha", PRV: 1})
	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.App.SaveReview(l.Colonies, app.ReviewOpts{Read: true})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]app.ReviewMod{}
	for _, m := range r.Mods {
		by[m.PackageID] = m
	}
	if p, ok := by["tester.patcher"]; !ok || !p.Functional || !p.Detected || p.Adds != 0 {
		t.Fatalf("patcher: %+v", p)
	}
	if c := by["tester.chairs"]; c.Functional || c.Adds != 1 || c.Seen != 0 {
		t.Fatalf("chairs, never seen: %+v", c)
	}
}

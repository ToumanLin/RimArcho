package view_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16IgnoreStopsEveryAddedThing: "N added things cannot load" stands for N problems of
// one Mod, and its Ignore stops all of them (16 §2.4; VM V1 2026-12-23: 6 became 5).
func TestRule16IgnoreStopsEveryAddedThing(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Kid"), testkit.Mod{PackageID: "tester.kid", Name: "Kid", Author: "Tester", Files: map[string]string{
		"Defs/Kid.xml": `<Defs><ThingDef ParentName="NoBase"><defName>Kid_A</defName></ThingDef><ThingDef ParentName="NoBase"><defName>Kid_B</defName></ThingDef><ThingDef ParentName="NoBase"><defName>Kid_C</defName></ThingDef></Defs>`}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.kid")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	find := func() *view.Need {
		n := needsOf(t, e)
		for i := range n.Items {
			if n.Items[i].Kind == "def.parent-missing" {
				return &n.Items[i]
			}
		}
		return nil
	}
	it := find()
	if it == nil || len(it.Parts) != 3 {
		t.Fatalf("item: %+v", it)
	}
	for _, a := range it.Actions {
		if a.Kind == view.ActIgnore {
			if len(a.Refs) != 3 {
				t.Errorf("ignore refs %v", a.Refs)
			}
			if _, err := view.Do(e.App, a, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	if it = find(); it != nil {
		t.Fatalf("still there: %q", it.Text)
	}
}

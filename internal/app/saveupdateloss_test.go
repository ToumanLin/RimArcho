package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// updateKurin writes a new version of Kurin with defs and, unless dll is false, its assembly.
func updateKurin(t *testing.T, e *testkit.Env, defs string, dll bool) {
	t.Helper()
	dir := filepath.Join(e.Workshop, "3000000005")
	e.WriteFile(filepath.Join(dir, "Defs", "Kurin.xml"), "<Defs>"+defs+"</Defs>\n")
	if !dll {
		b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "Assembly-CSharp.dll"))
		if err != nil {
			t.Fatal(err)
		}
		e.WriteFile(filepath.Join(dir, "Assemblies", "ModA.dll"), string(b))
	}
	e.Advance(time.Hour)
	e.MustRun("scan")
	e.MustRun("analyze")
}

const (
	kurinRace    = "<ThingDef><defName>Kurin_Race</defName></ThingDef>"
	kurinFaction = "<FactionDef><defName>KurinClan</defName></FactionDef>"
	kurinTail    = "<HediffDef><defName>KurinTail</defName></HediffDef>"
	kurinTea     = "<ThingDef><defName>KurinTea</defName></ThingDef>"
)

func removedRow(c *app.SaveCheck) *app.SaveIssue {
	for i := range c.Issues {
		if c.Issues[i].Kind == app.IssueUpdateRemoved {
			return &c.Issues[i]
		}
	}
	return nil
}

func kurinSave(t *testing.T, e *testkit.Env) {
	t.Helper()
	writeOwnersSave(t, e, "Foxes.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.kurin"}, Names: []string{"Core", "Alpha", "Kurin"},
		SteamIDs: []string{"", "3000000002", "3000000005"}, Faction: "New Arrivals", Body: kurinBody})
	if err := e.App.RunSavesIndex("", nil, nil); err != nil {
		t.Fatal(err)
	}
}

// 12 §4.9: when an update of a listed Mod removes Defs a save uses, Can it load? names the Mod,
// what was removed and how much of it the save has. What the save does not use, and an
// update that removes nothing, say nothing; a later update that brings it back clears the row.
func TestRule12UpdateRemovedDefs(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	kurinSave(t, e)
	if r := removedRow(checkNamed(t, e, "Foxes")); r != nil {
		t.Fatalf("before any update: %+v", r)
	}
	updateKurin(t, e, kurinRace+kurinFaction+kurinTail+kurinTea+"<ThingDef><defName>KurinNew</defName></ThingDef>", true)
	if r := removedRow(checkNamed(t, e, "Foxes")); r != nil {
		t.Fatalf("an update that adds: %+v", r)
	}
	updateKurin(t, e, kurinRace+kurinFaction+kurinTail+kurinTea, true) // KurinNew goes; the save has none
	if r := removedRow(checkNamed(t, e, "Foxes")); r != nil {
		t.Fatalf("removed, not in the save: %+v", r)
	}
	updateKurin(t, e, kurinRace+kurinFaction+kurinTail, true)
	c := checkNamed(t, e, "Foxes")
	r := removedRow(c)
	if r == nil || r.Level != app.LevelWarning || c.Level != app.LevelWarning || len(r.Mods) != 1 || r.Mods[0].PackageID != "tester.kurin" {
		t.Fatalf("tea removed: %v %+v", issueKinds(c), r)
	}
	if o := r.Owns; len(o.Defs) != 1 || o.Defs[0].Type != "ThingDef" || o.Defs[0].Uses != 2 || len(o.Defs[0].Names) != 1 || o.Defs[0].Names[0] != "KurinTea" || o.Severe() {
		t.Fatalf("owns %+v", o)
	}
	if out := e.MustRun("saves", "show", "Foxes"); !strings.Contains(out, "update of this Mod removed 2 things") || !strings.Contains(out, "saves ignore tester.kurin") {
		t.Fatalf("saves show:\n%s", out)
	}
	updateKurin(t, e, kurinRace+kurinFaction+kurinTail+kurinTea, true)
	if r := removedRow(checkNamed(t, e, "Foxes")); r != nil {
		t.Fatalf("brought back: %+v", r)
	}
}

// 12 §4.9: a removed race, faction or type is an error, as the game cannot load what is made
// of it; a type is named with its Mod instead of as a type no Mod is known for.
func TestRule12UpdateRemovedSevere(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	kurinSave(t, e)
	updateKurin(t, e, kurinTail+kurinTea, false)
	c := checkNamed(t, e, "Foxes")
	r := removedRow(c)
	if r == nil || r.Level != app.LevelError || c.Has(app.IssueClassMissing) {
		t.Fatalf("rows %v %+v", issueKinds(c), r)
	}
	if o := r.Owns; len(o.Colonists) != 1 || o.Colonists[0].Race != "Kurin_Race" || o.Colonists[0].Alive != 2 || o.Colonists[0].Dead != 1 ||
		len(o.Factions) != 1 || o.Factions[0] != "Kurin Clan" || len(o.Classes) != 1 || o.Classes[0] != "ModA.CompBroken" {
		t.Fatalf("owns %+v", o)
	}
}

// 12 §4.9: another listed Mod that provides the same Def keeps the save whole: no row.
func TestRule12UpdateRemovedProvidedElsewhere(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	kurinSave(t, e)
	e.WriteFile(filepath.Join(e.Workshop, "3000000002", "Defs", "Tea.xml"), "<Defs>"+kurinTea+"</Defs>\n")
	updateKurin(t, e, kurinRace+kurinFaction+kurinTail, true)
	if r := removedRow(checkNamed(t, e, "Foxes")); r != nil {
		t.Fatalf("moved to Alpha: %+v", r)
	}
}

// 12 §4.9: load folders that follow the list do not count as removal: the file is still in
// the Mod. A file the same update deleted does count.
func TestRule12UpdateRemovedNotConditionalFolders(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	dir := filepath.Join(e.Workshop, "3000000005")
	e.WriteFile(filepath.Join(dir, "LoadFolders.xml"), `<loadFolders><v1.6><li>/</li><li IfModActive="tester.alpha">Extra</li></v1.6></loadFolders>`)
	e.WriteFile(filepath.Join(dir, "Extra", "Defs", "Tea.xml"), "<Defs>"+kurinTea+"</Defs>\n")
	updateKurin(t, e, kurinRace+kurinFaction+kurinTail, true)
	kurinSave(t, e)
	e.MustRun("disable", "tester.alpha")
	updateKurin(t, e, kurinRace+kurinFaction, true)
	r := removedRow(checkNamed(t, e, "Foxes"))
	if r == nil || len(r.Owns.Defs) != 1 || r.Owns.Defs[0].Type != "HediffDef" {
		t.Fatalf("want only the hediff: %+v", r)
	}
}

// 12 §4.9: the row offers Ignore. An ignored Mod's row stays away until an update removes
// more; Settings › Ignored warnings lists it and restores it.
func TestRule12UpdateRemovedIgnore(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	kurinSave(t, e)
	updateKurin(t, e, kurinRace+kurinFaction+kurinTail, true)
	r := removedRow(checkNamed(t, e, "Foxes"))
	if r == nil || len(r.Fixes) != 2 || r.Fixes[0].Action != app.FixBackup || r.Fixes[1].Action != app.FixIgnore {
		t.Fatalf("row %+v", r)
	}
	e.MustRun("saves", "ignore", "tester.kurin")
	if r := removedRow(checkNamed(t, e, "Foxes")); r != nil {
		t.Fatalf("ignored: %+v", r)
	}
	es, err := e.App.IgnoredOthers()
	if err != nil || len(es) != 1 || es[0].Kind != app.IgnoredSaveLoss || es[0].Mod != "Kurin" {
		t.Fatalf("listed %+v %v", es, err)
	}
	e.MustRun("problems", "unignore", es[0].ID)
	if removedRow(checkNamed(t, e, "Foxes")) == nil {
		t.Fatal("restored: no row")
	}
	e.MustRun("saves", "ignore", "tester.kurin")
	updateKurin(t, e, kurinRace+kurinFaction, true)
	if r := removedRow(checkNamed(t, e, "Foxes")); r == nil || len(r.Owns.Defs) != 2 {
		t.Fatalf("removed more: %+v", r)
	}
}

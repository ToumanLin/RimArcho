package app_test

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 12 §1.5: a pack's save is attributed to the pack's own copies, or to the library's copy of
// the packageId while the pack's copy has no content facts.
func TestRule12PackSaveUsesLibraryCopyWithoutFacts(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("3100000000", testkit.Mod{PackageID: "tester.a", Name: "Alpha", Files: map[string]string{"Defs/Content.xml": "<Defs><ThingDef><defName>Clothes</defName><apparel/></ThingDef></Defs>"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze")
	e.MustRun("pack", "build", "cp")
	path := filepath.Join(e.App.PacksDir(), "cp", "userdata", "Saves", "Packed.rws")
	e.WriteFile(path, testkit.SaveXML(testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.a"},
		Body: `<things><li><def>Clothes</def></li></things>`}))
	s, _, err := e.App.FindSave("Packed")
	if err != nil {
		t.Fatal(err)
	}
	if s.Pack != "cp" {
		t.Fatalf("pack %q", s.Pack)
	}
	if _, err := e.App.SaveFacts(s, true); err != nil {
		t.Fatal(err)
	}
	content := func() map[string]string {
		t.Helper()
		s, _, err := e.App.FindSave("Packed")
		if err != nil {
			t.Fatal(err)
		}
		c, err := e.App.SaveContent(s)
		if err != nil {
			t.Fatal(err)
		}
		if len(c.Unchecked) != 0 {
			t.Fatalf("unchecked %v", c.Unchecked)
		}
		return contentEntries(c)
	}
	// Another copy of the packageId in Mods/ is what the library resolves it to now: the
	// pack's own copy, with its facts, still counts.
	e.WriteMod(filepath.Join(e.Game, "Mods", "AlphaLocal"), testkit.Mod{PackageID: "tester.a", Name: "Alpha", Files: map[string]string{"Defs/Content.xml": "<Defs><ThingDef><defName>Clothes</defName><category>Building</category></ThingDef></Defs>"}})
	e.MustRun("scan")
	e.MustRun("analyze")
	if got := content(); got["Alpha/apparel/Clothes"] != "1" {
		t.Fatalf("the pack's own copy: %v", got)
	}
	// Without content facts for the pack's copy the library's copy stands in.
	p, err := e.App.ReadPack("cp")
	if err != nil {
		t.Fatal(err)
	}
	for _, en := range p.Entries {
		if en.Instance != "" {
			if _, err := e.App.Store.DB.Exec(`DELETE FROM content_state WHERE instance_id=?`, en.Instance); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := content(); got["Alpha/buildings/Clothes"] != "1" {
		t.Fatalf("the library's copy standing in: %v", got)
	}
}

// 12 §4.8: a save belongs to its Saves folder, so to every Game Config using that folder
// ("main, second"), never one of them picked.
func TestRule12SharedFolderNamesEveryConfig(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.WriteSave("Colony.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "brrainz.harmony", "tester.a"}, ModTime: e.Now().Add(-time.Hour)})
	e.MustRun("env", "add", "second", "--game", e.OtherGame("Other", "1.6.4633 rev1261"), "--saves", "shared")
	for _, cur := range []string{"main", "second"} {
		e.MustRun("env", "use", cur)
		s, _, err := e.App.FindSave("Colony")
		if err != nil {
			t.Fatal(err)
		}
		if got := view.FolderOwner(s.Folder); got != "main, second" {
			t.Fatalf("with %s current: owner %q", cur, got)
		}
	}
}

// 12 §4.8: what a save needs (12 §4.7) does not depend on which Game Config is current.
func TestRule12NeedsDoNotDependOnConfig(t *testing.T) {
	t.Parallel()
	e := contentFixture(t)
	e.WriteSave("Content.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.a", "tester.b", "tester.c"},
		Body: `<things><li><def>Clothes</def></li><li><def>Table</def></li></things>`})
	needs := func() string {
		t.Helper()
		s, _, err := e.App.FindSave("Content")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.App.SaveFacts(s, true); err != nil {
			t.Fatal(err)
		}
		c, err := e.App.SaveContent(s)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(c.Needs)
		return string(b)
	}
	main := needs()
	// Another installation whose Mods/ has its own copy of tester.a, enabled and analysed
	// there: current, it resolves the packageId differently.
	other := e.OtherGame("Other", "1.6.4633 rev1261")
	e.WriteMod(filepath.Join(other, "Mods", "AlphaLocal"), testkit.Mod{PackageID: "tester.a", Name: "Alpha local", Files: map[string]string{"Defs/Content.xml": "<Defs><ThingDef><defName>Clothes</defName><category>Building</category></ThingDef></Defs>"}})
	e.MustRun("env", "add", "second", "--game", other, "--saves", "own")
	e.MustRun("env", "use", "second")
	e.MustRun("scan")
	e.MustRun("enable", refOf(t, e, "Alpha local", ""))
	e.MustRun("analyze")
	if other := needs(); other != main {
		t.Fatalf("needs with main current:\n%s\nwith second current:\n%s", main, other)
	}
}

// 12 §4.6 "Classes": a Mod's type is looked up as the value and with each of
// store.SaveNamespaces before it; a simple name found nowhere is looked up as a nested
// type's inner name.
func TestRule12ClassLookupForms(t *testing.T) {
	t.Parallel()
	e := ownersFixture(t)
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	kurin := ""
	for _, m := range ix.Mods {
		if m.PackageID == "tester.kurin" {
			kurin = m.ID
		}
	}
	for _, name := range []string{"RimWorld.KurinComp", "Outer+KurinInner"} {
		if _, err := e.App.Store.DB.Exec(`INSERT INTO type_fact(set_id,file_ix,type_name) SELECT dll_set_id,0,? FROM content_state WHERE instance_id=? AND dll_set_id IS NOT NULL`, name, kurin); err != nil {
			t.Fatal(err)
		}
	}
	spec := testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha", "tester.kurin"}, Names: []string{"Core", "Alpha", "Kurin"},
		SteamIDs: []string{"", "3000000002", "3000000005"}, Faction: "New Arrivals",
		Body: `<components><li Class="KurinComp" /><li Class="KurinInner" /><li Class="NoSuchType" /></components>`}
	writeOwnersSave(t, e, "Typed.rws", spec)
	if err := e.App.RunSavesIndex("", nil, nil); err != nil {
		t.Fatal(err)
	}
	c := checkNamed(t, e, "Typed")
	text := strings.Join(issueKinds(c), "\n")
	if !strings.Contains(text, "NoSuchType") || strings.Contains(text, "KurinComp") || strings.Contains(text, "KurinInner") {
		t.Fatalf("issues:\n%s", text)
	}
	// Kurin out of the list: both classes are what it owns.
	e.MustRun("disable", "pkg:tester.kurin")
	c = checkNamed(t, e, "Typed")
	var owned []string
	for _, is := range c.Issues {
		if is.Owns != nil && slices.ContainsFunc(is.Mods, func(m app.SaveMod) bool { return m.PackageID == "tester.kurin" }) {
			owned = is.Owns.Classes
		}
	}
	if !slices.Contains(owned, "KurinComp") || !slices.Contains(owned, "KurinInner") {
		t.Fatalf("Kurin owns classes %v; issues %v", owned, issueKinds(c))
	}
}

// 12 §4.4: Create a list from this save makes a plan of the save's Mods as an import does:
// a Mod that is not installed stays, marked missing with its name, and the first version's
// source is import.
func TestRule12ListFromSaveKeepsMissing(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	s, _, err := e.App.FindSave("Tundra 2")
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := view.NewPlan(e.App, "From save", s.Path)
	if err != nil || p == nil {
		t.Fatalf("new plan: %v", err)
	}
	vs, err := e.App.Store.Versions(p.ID)
	if err != nil || len(vs) == 0 {
		t.Fatalf("versions %v: %v", vs, err)
	}
	if vs[0].Source != "import" || !strings.Contains(vs[0].Entries, `"m":"tester.gone"`) || !strings.Contains(vs[0].Entries, "Gone Mod") {
		t.Fatalf("first version %+v", vs[0])
	}
}

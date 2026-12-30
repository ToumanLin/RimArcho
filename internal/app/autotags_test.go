package app_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// autoTagEnv: a hair Mod, a gun Mod and a patch-only Mod that changes the guns, enabled and
// analysed, so their Def facts and Patches targets are stored.
func autoTagEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	e.AddWorkshop("4001", testkit.Mod{PackageID: "tester.hair", Name: "Hairs", Files: map[string]string{
		"Defs/Hair.xml": `<Defs><HairDef><defName>H1</defName></HairDef><HairDef><defName>H2</defName></HairDef><HairDef><defName>H3</defName></HairDef><BeardDef><defName>B1</defName></BeardDef></Defs>`}})
	e.AddWorkshop("4002", testkit.Mod{PackageID: "tester.guns", Name: "Guns", Files: map[string]string{
		"Defs/Guns.xml": `<Defs><ThingDef Name="TGunBase" Abstract="True"><category>Item</category><verbs><li/></verbs></ThingDef>` +
			`<ThingDef ParentName="TGunBase"><defName>TGun_A</defName></ThingDef><ThingDef ParentName="TGunBase"><defName>TGun_B</defName></ThingDef><ThingDef ParentName="TGunBase"><defName>TGun_C</defName></ThingDef></Defs>`}})
	e.AddWorkshop("4003", testkit.Mod{PackageID: "tester.gunpatch", Name: "Gun Patch", Files: map[string]string{
		"Patches/Guns.xml": `<Patch><Operation Class="PatchOperationReplace"><xpath>Defs/ThingDef[defName="TGun_A"]/statBases/Mass</xpath><value><Mass>2</Mass></value></Operation>` +
			`<Operation Class="PatchOperationReplace"><xpath>Defs/ThingDef[defName="TGun_B"]/statBases/Mass</xpath><value><Mass>2</Mass></value></Operation></Patch>`}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.hair", "tester.guns", "tester.gunpatch")
	e.AddEnv(false)
	e.MustRun("scan")
	if got := shownIDs(t, e, "Hairs"); len(got) != 0 {
		t.Fatalf("before any analysis: %v", got) // and the index has worked them out once
	}
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	return e
}

func shownIDs(t *testing.T, e *testkit.Env, name string) []string {
	t.Helper()
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ix.Mods {
		if m.Name == name {
			var out []string
			for _, a := range ix.AutoTagsFor(m.ID) {
				out = append(out, a.ID)
			}
			return out
		}
	}
	t.Fatalf("no mod %q", name)
	return nil
}

// 07 §6.1: suggestions come from the stored Def facts (types, and ThingDefs through their
// abstract parents) and from the Defs a patch-only Mod's Patches change; they are not the
// player's tags.
func TestRule07AutoTagsFromStoredFacts(t *testing.T) {
	e := autoTagEnv(t)
	if got := shownIDs(t, e, "Hairs"); !slices.Equal(got, []string{"looks"}) {
		t.Fatalf("Hairs: %v", got)
	}
	if got := shownIDs(t, e, "Guns"); !slices.Equal(got, []string{"weapons"}) {
		t.Fatalf("Guns: %v", got)
	}
	if got := shownIDs(t, e, "Gun Patch"); !slices.Equal(got, []string{"weapons"}) {
		t.Fatalf("Gun Patch: %v", got)
	}
	out := e.MustRun("tag", "suggested", "tester.hair")
	if !strings.Contains(out, "looks (4 Defs: HairDef, BeardDef)") {
		t.Fatalf("tag suggested: %s", out)
	}
	if out := e.MustRun("tag", "list"); strings.Contains(out, "looks") || strings.Contains(out, "Hair & looks") {
		t.Fatalf("a suggestion is listed as a player tag: %s", out)
	}
	if out := e.MustRun("list", "--filter", "autotag:weapons"); !strings.Contains(out, "Guns") || !strings.Contains(out, "Gun Patch") || strings.Contains(out, "Hairs") {
		t.Fatalf("autotag:weapons: %s", out)
	}
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	res, err := lib.Filter(app.LibQuery{Include: []string{"autotag:looks"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Matches) != 1 || res.Matches[0].Name != "Hairs" {
		t.Fatalf("library autotag:looks: %d matches", len(res.Matches))
	}
	// a command that never loads the list (a new archo process: archo list, tag suggested)
	// reads the environment's game version
	e.App.Store.MM = ""
	e.MustRun("tag", "hide", "tester.guns", "genes") // a new index
	e.App.Store.MM = ""
	if got := shownIDs(t, e, "Hairs"); !slices.Equal(got, []string{"looks"}) {
		t.Fatalf("without the list's game version: %v", got)
	}
}

// 07 §6.1: adopting a suggestion makes it the player's tag (it no longer shows as a
// suggestion and stays when the suggestion goes); hiding is per Mod; switching off is for
// every Mod; a suggestion shown under one of the player's tags is not shown on Mods that
// already have that tag. Every answer can be undone.
func TestRule07AutoTagAnswers(t *testing.T) {
	e := autoTagEnv(t)
	e.MustRun("tag", "adopt", "tester.hair", "looks")
	if got := shownIDs(t, e, "Hairs"); len(got) != 0 {
		t.Fatalf("adopted, still suggested: %v", got)
	}
	if out := e.MustRun("tag", "list"); !strings.Contains(out, "Hair & looks") {
		t.Fatalf("adopted tag missing: %s", out)
	}
	e.MustRun("tag", "off", "looks")
	if out := e.MustRun("mod", "tester.hair"); !strings.Contains(out, "Hair & looks") {
		t.Fatalf("switching the suggestion off removed the adopted tag: %s", out)
	}
	e.MustRun("tag", "on", "looks")

	e.MustRun("tag", "hide", "tester.guns", "weapons")
	if got := shownIDs(t, e, "Guns"); len(got) != 0 {
		t.Fatalf("hidden, still shown: %v", got)
	}
	if got := shownIDs(t, e, "Gun Patch"); !slices.Equal(got, []string{"weapons"}) {
		t.Fatalf("hiding is per Mod: %v", got)
	}
	if out := e.MustRun("tag", "suggested", "tester.guns"); !strings.Contains(out, "hidden for this Mod") {
		t.Fatalf("hidden not named: %s", out)
	}
	e.MustRun("tag", "unhide", "tester.guns", "weapons")

	e.MustRun("tag", "off", "weapons")
	if got := append(shownIDs(t, e, "Guns"), shownIDs(t, e, "Gun Patch")...); len(got) != 0 {
		t.Fatalf("switched off, still shown: %v", got)
	}
	e.MustRun("tag", "on", "weapons")

	e.MustRun("tag", "add", "tester.guns", "firearms")
	e.MustRun("tag", "map", "weapons", "firearms")
	if got := shownIDs(t, e, "Guns"); len(got) != 0 {
		t.Fatalf("has the mapped tag, still suggested: %v", got)
	}
	ix, _ := e.App.Index()
	for _, m := range ix.Mods {
		if m.Name == "Gun Patch" {
			got := ix.AutoTagsFor(m.ID)
			if len(got) != 1 || got[0].Name != "firearms" || !got[0].Mapped {
				t.Fatalf("mapped suggestion: %+v", got)
			}
		}
	}
	e.MustRun("tag", "adopt", "tester.gunpatch", "weapons")
	if out := e.MustRun("mod", "tester.gunpatch"); !strings.Contains(out, "firearms") {
		t.Fatalf("adopting a mapped suggestion adds the player's tag: %s", out)
	}
	e.MustRun("tag", "map", "weapons")
	if out := e.MustRun("list", "--filter", "has:auto"); !strings.Contains(out, "Guns") || strings.Contains(out, "Hairs") {
		t.Fatalf("has:auto: %s", out)
	}

	// the Mod updates: its suggestions are worked out again; the adopted tag and a hidden
	// suggestion stay
	e.MustRun("tag", "hide", "tester.hair", "genes")
	e.WriteFile(filepath.Join(e.Workshop, "4001", "Defs", "Hair.xml"), `<Defs><GeneDef><defName>G1</defName></GeneDef><GeneDef><defName>G2</defName></GeneDef><XenotypeDef><defName>X1</defName></XenotypeDef><AbilityDef><defName>A1</defName></AbilityDef><AbilityDef><defName>A2</defName></AbilityDef><AbilityDef><defName>A3</defName></AbilityDef><AbilityDef><defName>A4</defName></AbilityDef><AbilityDef><defName>A5</defName></AbilityDef></Defs>`)
	e.Advance(time.Hour)
	e.MustRun("scan")
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	if got := shownIDs(t, e, "Hairs"); !slices.Equal(got, []string{"abilities"}) {
		t.Fatalf("after the update: %v (genes hidden, abilities new)", got)
	}
	if out := e.MustRun("mod", "tester.hair"); !strings.Contains(out, "Hair & looks") {
		t.Fatalf("the adopted tag went with the update: %s", out)
	}
	if _, code := e.Run("tag", "off", "balance-and-nonsense"); code == 0 {
		t.Fatal("an unknown suggestion was accepted")
	}
}

// 07 §6.1: a Workshop Mod in Ember's table is suggested the table's tags, not the rules' (a
// newer table in the home's cache is read instead of the bundled one); a sub-tag counts as its
// top-level tag for autotag:<top>, and switching off or hiding the top-level tag covers its
// sub-tags. Adopting it for all Mods at once (Add this tag to these mods) tags only those it
// is shown for.
func TestRule07EmberTableFirst(t *testing.T) {
	e := testkit.New(t)
	e.AddWorkshop("5001", testkit.Mod{PackageID: "tester.hairember", Name: "Hairs E", Files: map[string]string{
		"Defs/Hair.xml": `<Defs><HairDef><defName>H1</defName></HairDef><HairDef><defName>H2</defName></HairDef><HairDef><defName>H3</defName></HairDef></Defs>`}})
	e.AddWorkshop("5002", testkit.Mod{PackageID: "tester.gunsember", Name: "Guns E"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.hairember", "tester.gunsember")
	e.WriteFile(filepath.Join(e.Home, "cache", "ember-tags.txt"), "5001:pawn-control\n5002:guns,xenotypes,nosuchtag\nnot-a-line\n")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	if got := shownIDs(t, e, "Hairs E"); !slices.Equal(got, []string{"pawn-control"}) {
		t.Fatalf("hair Mod in the table: %v, want the table's pawn-control, not the rules' looks", got)
	}
	if got := shownIDs(t, e, "Guns E"); !slices.Equal(got, []string{"guns", "xenotypes"}) {
		t.Fatalf("Mod with no facts in the table: %v, want guns, xenotypes", got)
	}
	if out := e.MustRun("list", "--filter", "autotag:weapons"); !strings.Contains(out, "Guns E") || strings.Contains(out, "Hairs E") {
		t.Fatalf("autotag:weapons should match the guns sub-tag:\n%s", out)
	}
	if out := e.MustRun("tag", "suggested"); !strings.Contains(out, "Pawn control") {
		t.Fatalf("tag suggested lists no sub-tags:\n%s", out)
	}
	e.MustRun("tag", "off", "qol")
	if got := shownIDs(t, e, "Hairs E"); len(got) != 0 {
		t.Fatalf("quality of life off, its sub-tag still shown: %v", got)
	}
	e.MustRun("tag", "on", "qol")
	e.MustRun("tag", "hide", "tester.gunsember", "weapons")
	if got := shownIDs(t, e, "Guns E"); !slices.Equal(got, []string{"xenotypes"}) {
		t.Fatalf("weapons hidden for the Mod: %v, want xenotypes only", got)
	}
	e.MustRun("tag", "unhide", "tester.gunsember", "weapons")

	// the Tag manager's "Add this tag to these mods" (nil: every Mod): only the Mods the
	// suggestion (or a sub-tag of it) is shown for
	tag, n, err := e.App.AdoptAutoTagMany(nil, "weapons", "Weapons & combat", "")
	if err != nil || tag != "Weapons & combat" || n != 1 {
		t.Fatalf("bulk adopt: %q %d %v, want Weapons & combat on 1 Mod", tag, n, err)
	}
	if out := e.MustRun("mod", "tester.gunsember"); !strings.Contains(out, "tags: Weapons & combat") {
		t.Fatalf("bulk adopt missed the guns Mod:\n%s", out)
	}
	if out := e.MustRun("mod", "tester.hairember"); strings.Contains(out, "Weapons & combat") {
		t.Fatalf("bulk adopt tagged a Mod the suggestion is not shown for:\n%s", out)
	}
}

// 07 §6.1: adopting a suggested sub-tag keeps its place: it goes under the player's tag that
// means its top-level tag, else under a new one of that name; --no-parent leaves it alone. A
// tag the player has already stays where they put it. A Mod in the parent through a sub-tag is
// not suggested the top-level tag any more.
func TestRule07AdoptKeepsParent(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for i, n := range []string{"one", "two", "three"} {
		e.AddWorkshop("500"+string(rune('1'+i)), testkit.Mod{PackageID: "tester." + n, Name: n})
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.one", "tester.two", "tester.three")
	e.WriteFile(filepath.Join(e.Home, "cache", "ember-tags.txt"), "5001:guns,weapons\n5002:melee\n5003:pawn-control\n")
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	e.MustRun("tag", "add", "tester.three", "Arms")
	e.MustRun("tag", "map", "weapons", "Arms")
	parent := func(tag string) string {
		t.Helper()
		ps, err := e.App.Store.TagParents()
		if err != nil {
			t.Fatal(err)
		}
		return ps[strings.ToLower(tag)]
	}
	e.MustRun("tag", "adopt", "tester.one", "guns")
	if got := parent("Guns"); got != "Arms" {
		t.Fatalf("Guns is under %q, want the player's Arms", got)
	}
	if got := shownIDs(t, e, "one"); len(got) != 0 {
		t.Fatalf("in Arms through Guns, still suggested %v", got)
	}
	e.MustRun("tag", "adopt", "tester.three", "pawn-control", "--no-parent")
	if got := parent("Pawn control"); got != "" {
		t.Fatalf("--no-parent: under %q", got)
	}
	e.MustRun("tag", "parent", "Guns", "--clear")
	e.MustRun("tag", "remove", "tester.one", "Guns")
	e.MustRun("tag", "add", "tester.two", "Guns")
	e.MustRun("tag", "adopt", "tester.one", "guns")
	if got := parent("Guns"); got != "" {
		t.Fatalf("a tag the player had went under %q", got)
	}
}

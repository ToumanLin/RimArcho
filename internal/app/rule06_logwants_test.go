package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// modList makes a 1.6 game with these Mods enabled in this order (packageId "tester." + name)
// and analyses it. A file named *.dll is copied from the synthetic assemblies.
func modList(t *testing.T, mods ...testkit.Mod) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	modListIn(t, e, mods...)
	return e
}

// modListIn is modList for an environment that has files of its own already.
func modListIn(t *testing.T, e *testkit.Env, mods ...testkit.Mod) {
	t.Helper()
	active := []string{"ludeon.rimworld"}
	for _, m := range mods {
		dir := filepath.Join(e.Game, "Mods", m.Name)
		for rel, from := range m.Files {
			if filepath.Ext(rel) == ".dll" {
				b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), filepath.FromSlash(from)))
				if err != nil {
					t.Fatal(err)
				}
				m.Files[rel] = string(b)
			}
		}
		if m.PackageID == "" {
			m.PackageID = "tester." + m.Name
		}
		m.Author = "Tester"
		e.WriteMod(dir, m)
		active = append(active, m.PackageID)
	}
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
}

// wantRoles attributes the log text and compares the roles of the cluster whose key has sub.
func wantRoles(t *testing.T, e *testkit.Env, text, sub string, want map[string]string) {
	t.Helper()
	head := "RimWorld 1.6.4633 rev1261\n"
	if strings.HasPrefix(text, "20") { // 1.7 writes the time and the level before each message
		head = "2026-12-31 11:19:07.891  INFO [Verse] " + head
	}
	rep, err := e.App.AnalyzeLogText(head + text)
	if err != nil {
		t.Fatal(err)
	}
	roles, out := ruleCluster(t, e, rep, sub)
	for pkg, role := range want {
		if roles[pkg] != role {
			t.Errorf("%s: %s is %q, want %q (all %v)\n%s", sub, pkg, roles[pkg], role, roles, out)
		}
	}
}

// TestRule06TextureOfAnotherMod: the game reports a missing texture where the graphic is built.
// The Mod whose XML names the path is the source, not the Mod on the stack that draws or measures
// the thing first; that one stays the source when nobody's files name the path (06 §3).
func TestRule06TextureOfAnotherMod(t *testing.T) {
	t.Parallel()
	thing := "<Defs>\n  <ThingDef>\n    <defName>Tester_Stool</defName>\n    <graphicData>\n      <texPath>Things/Tester/Stool</texPath>\n    </graphicData>\n  </ThingDef>\n</Defs>\n"
	e := modList(t,
		testkit.Mod{Name: "artist", Files: map[string]string{"Defs/Stool.xml": thing}},
		testkit.Mod{Name: "drawer", Files: map[string]string{"Assemblies/ModA.dll": "ModA.dll"}})
	line := func(p string) string {
		return "Failed to find any textures at " + p + " while constructing Multi(initPath=" + p + ", color=RGBA(1.000, 1.000, 1.000, 1.000), colorTwo=RGBA(1.000, 1.000, 1.000, 1.000))\nVerse.Graphic_Multi:Init (Verse.GraphicRequest)\nModA.Boot:Measure (Verse.ThingDef)\n\n"
	}
	wantRoles(t, e, line("Things/Tester/Stool"), "Tester/Stool", map[string]string{"tester.artist": "source", "tester.drawer": "mentioned"})
	wantRoles(t, e, line("Things/Tester/Nobody"), "Tester/Nobody", map[string]string{"tester.artist": "", "tester.drawer": "source"})
}

// TestRule06ParentOfANamedNode: "Could not find parent node named P for node …. Full node: <T
// Name="N" …>" names the abstract def that asks for P: its Mod is the source, and a Mod that has P
// but is not enabled is the missing dependency (06 §3).
func TestRule06ParentOfANamedNode(t *testing.T) {
	t.Parallel()
	e := modList(t, testkit.Mod{Name: "crates", Files: map[string]string{
		"Defs/Crates.xml": "<Defs>\n  <ThingDef Name=\"Tester_CrateBase\" ParentName=\"Tester_ShelfBase\" Abstract=\"True\">\n    <label>crate</label>\n  </ThingDef>\n</Defs>\n"}})
	wantRoles(t, e, "XML error: Could not find parent node named \"Tester_ShelfBase\" for node \"ThingDef\". Full node: <ThingDef Name=\"Tester_CrateBase\" ParentName=\"Tester_ShelfBase\" Abstract=\"True\"><label>crate</label></ThingDef>\n\n",
		"Tester_ShelfBase", map[string]string{"tester.crates": "source"})
}

// TestRule06PatchedInReference: a def that asks for a missing def is its own Mod's fault, unless
// the missing name stands in none of that Mod's files: then the patch of another Mod put it there,
// and the patching Mod is the source. A def type of a Mod is written with its namespace in XML and
// in the log alike (06 §3).
func TestRule06PatchedInReference(t *testing.T) {
	t.Parallel()
	thing := func(name, body string) string {
		return "<Defs>\n  <ThingDef>\n    <defName>" + name + "</defName>\n" + body + "  </ThingDef>\n</Defs>\n"
	}
	e := modList(t,
		testkit.Mod{Name: "vending", Files: map[string]string{"Defs/Machine.xml": thing("Tester_Machine", ""), "Defs/Own.xml": thing("Tester_Kiosk", "    <designationCategory>Tester_Own</designationCategory>\n")}},
		testkit.Mod{Name: "hosting", Files: map[string]string{"Patches/Menu.xml": "<Patch>\n  <Operation Class=\"PatchOperationAdd\">\n    <xpath>/Defs/ThingDef[defName=\"Tester_Machine\"]</xpath>\n    <value>\n      <designationCategory>Tester_Hosting</designationCategory>\n    </value>\n  </Operation>\n</Patch>\n"}},
		testkit.Mod{Name: "turrets", Files: map[string]string{"Defs/Turret.xml": "<Defs>\n  <Tester.TurretDef>\n    <defName>Tester_Turret</defName>\n    <shotSound>Tester_Bang</shotSound>\n  </Tester.TurretDef>\n</Defs>\n"}})
	line := func(typ, name, wanter string) string {
		return "Could not resolve cross-reference: No " + typ + " named " + name + " found to give to " + wanter + "\n\n"
	}
	wantRoles(t, e, line("Verse.DesignationCategoryDef", "Tester_Hosting", "Verse.ThingDef Tester_Machine"), "Tester_Hosting", map[string]string{"tester.hosting": "source", "tester.vending": "mentioned"})
	wantRoles(t, e, line("Verse.DesignationCategoryDef", "Tester_Own", "Verse.ThingDef Tester_Kiosk"), "Tester_Own", map[string]string{"tester.vending": "source", "tester.hosting": ""})
	wantRoles(t, e, line("Verse.SoundDef", "Tester_Bang", "Tester.TurretDef Tester_Turret (using undefined sound instead)"), "Tester_Bang", map[string]string{"tester.turrets": "source"})
}

// TestRule06ReferenceHeldByAClass: "found to give to C C" is an object of the class C in some def the
// game does not name. When C is a Mod's own class and that Mod is no framework, its files
// made the object: it is the source, not the Mod whose files only name the missing def. A library's
// class is filled by the Mods that depend on it, declared or not: then the files decide (06 §3).
func TestRule06ReferenceHeldByAClass(t *testing.T) {
	t.Parallel()
	const line = "Could not resolve cross-reference: No Verse.ThingDef named Tester_Roll found to give to ModB.Boot ModB.Boot\n\n"
	owner := testkit.Mod{Name: "outposts", Files: map[string]string{"Assemblies/ModB.dll": "ModB.dll"}}
	food := testkit.Mod{Name: "sushi", Files: map[string]string{"Defs/Menu.xml": "<Defs>\n  <ThingDef>\n    <defName>Tester_Menu</defName>\n    <building>Tester_Roll</building>\n  </ThingDef>\n</Defs>\n"}}
	wantRoles(t, modList(t, owner, food), line, "Tester_Roll", map[string]string{"tester.outposts": "source", "tester.sushi": "mentioned"})
	owner = testkit.Mod{Name: "outposts", Files: map[string]string{"Assemblies/ModB.dll": "ModB.dll"}}
	food.Deps = []string{"tester.outposts"}
	wantRoles(t, modList(t, owner, food), line, "Tester_Roll", map[string]string{"tester.outposts": "mentioned", "tester.sushi": "source"})
	// Three Mods that build on it show a framework, also when they are switched off; one does not.
	food.Deps = nil
	for off, role := range map[int]string{1: "source", 3: "mentioned"} {
		e := testkit.New(t)
		for i := range off {
			n := fmt.Sprintf("off%d", i)
			e.WriteMod(filepath.Join(e.Game, "Mods", n), testkit.Mod{PackageID: "tester." + n, Name: n, Author: "Tester", Deps: []string{"tester.outposts"}})
		}
		modListIn(t, e, testkit.Mod{Name: "outposts", Files: map[string]string{"Assemblies/ModB.dll": "ModB.dll"}}, food)
		wantRoles(t, e, line, "Tester_Roll", map[string]string{"tester.outposts": role})
	}
}

// TestRule06WornTexture: for apparel the game adds the body type of the wearer to the path in the
// XML, so the missing file is …/Shirt_Hulk and the XML says …/Shirt. The Mod with the apparel is
// the source, not the one whose code draws it (06 §3).
func TestRule06WornTexture(t *testing.T) {
	t.Parallel()
	e := modList(t,
		testkit.Mod{Name: "clothes", Files: map[string]string{"Defs/Shirt.xml": "<Defs>\n  <ThingDef>\n    <defName>Tester_Shirt</defName>\n    <apparel>\n      <wornGraphicPath>Things/Tester/Shirt</wornGraphicPath>\n    </apparel>\n  </ThingDef>\n</Defs>\n"}},
		testkit.Mod{Name: "races", Files: map[string]string{"Assemblies/ModA.dll": "ModA.dll"}})
	const p = "Things/Tester/Shirt_Hulk"
	wantRoles(t, e, "Failed to find any textures at "+p+" while constructing Multi(initPath="+p+", color=RGBA(1.000, 1.000, 1.000, 1.000), colorTwo=RGBA(1.000, 1.000, 1.000, 1.000))\n"+
		"Verse.Graphic_Multi:Init (Verse.GraphicRequest)\nModA.Boot:Measure (Verse.ThingDef)\nRimWorld.ApparelGraphicRecordGetter:TryGetGraphicApparel (RimWorld.Apparel,RimWorld.BodyTypeDef,bool,RimWorld.ApparelGraphicRecord&)\n\n",
		p, map[string]string{"tester.clothes": "source", "tester.races": "mentioned"})
}

// TestRule06DefOfItsOwnFile: code asks for a def by name (a DefOf) and the game has none, although
// the Mod's own file defines it, and no other Mod names it. The Mod is the source: its file did
// not load, or the player's copy is another version (06 §3).
func TestRule06DefOfItsOwnFile(t *testing.T) {
	t.Parallel()
	e := modList(t, testkit.Mod{Name: "deepcold", Files: map[string]string{"Defs/Research.xml": "<Defs>\n  <ResearchProjectDef>\n    <defName>Tester_Sealing</defName>\n    <label>sealing</label>\n  </ResearchProjectDef>\n  <ResearchProjectDef>\n    <defName>Tester_Next</defName>\n    <prerequisites><li>Tester_Sealing</li></prerequisites>\n  </ResearchProjectDef>\n</Defs>\n"}})
	wantRoles(t, e, "Failed to find Verse.ResearchProjectDef named Tester_Sealing. There are 12 defs of this type loaded.\n\n", "Tester_Sealing", map[string]string{"tester.deepcold": "source"})
}

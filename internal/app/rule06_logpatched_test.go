package app_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// thingXML is a Defs file with one ThingDef.
func thingXML(name, body string) string {
	return "<Defs>\n  <ThingDef>\n    <defName>" + name + "</defName>\n" + body + "  </ThingDef>\n</Defs>\n"
}

// patchXML is a Patches file with one operation on the ThingDef.
func patchXML(class, name, field, value string) string {
	return "<Patch>\n  <Operation Class=\"" + class + "\">\n    <xpath>/Defs/ThingDef[defName=\"" + name + "\"]" + field + "</xpath>\n" + value + "  </Operation>\n</Patch>\n"
}

// TestRule06RemovedDef: a reference to a def that an enabled Mod defines fails because a third
// Mod's PatchOperationRemove takes the def out of the game. Whoever removed it is the source; who
// asks for it expects it rightly. Removing one field of the def is not removing the def (06 §3).
func TestRule06RemovedDef(t *testing.T) {
	t.Parallel()
	bench := testkit.Mod{Name: "bench", Files: map[string]string{"Defs/Bench.xml": thingXML("Tester_Bench", "    <label>bench</label>\n")}}
	user := testkit.Mod{Name: "user", Files: map[string]string{"Defs/Chair.xml": thingXML("Tester_Chair", "    <building>Tester_Bench</building>\n")}}
	const line = "Could not resolve cross-reference: No Verse.ThingDef named Tester_Bench found to give to Verse.ThingDef Tester_Chair\n\n"
	gone := modList(t, bench, user, testkit.Mod{Name: "remover", Files: map[string]string{"Patches/Gone.xml": patchXML("PatchOperationRemove", "Tester_Bench", "", "")}})
	wantRoles(t, gone, line, "Tester_Bench", map[string]string{"tester.remover": "source", "tester.user": "mentioned"})
	field := modList(t, bench, user, testkit.Mod{Name: "remover", Files: map[string]string{"Patches/Gone.xml": patchXML("PatchOperationRemove", "Tester_Bench", "/label", "")}})
	wantRoles(t, field, line, "Tester_Bench", map[string]string{"tester.remover": "", "tester.user": "source"})
}

// TestRule06FailedDefCheck: "Config error in X" is the game checking the loaded def X, so the Mod
// that defines X is the source, also when X is a recipe the game wrote for a thing (Make_…). When
// one other Mod's patch gives X, or a def X refers to, one of the fields that the check reads, that
// Mod is the source instead. When it is not known what the check reads, a patch makes it open: both
// are listed and nobody is the source. Nor is anybody when the message names a def that X's own XML
// does not: two defs clash, or something added the name. Defs of the game blame nobody (06 §3).
func TestRule06FailedDefCheck(t *testing.T) {
	t.Parallel()
	add := func(name, xml string) string {
		return patchXML("PatchOperationAdd", name, "", "    <value>\n      "+xml+"\n    </value>\n")
	}
	e := modList(t,
		testkit.Mod{Name: "stools", Files: map[string]string{
			"Defs/Stool.xml": thingXML("Tester_Stool", "    <label>stool</label>\n"),
			"Defs/Bare.xml":  thingXML("Tester_Bare", "")}},
		testkit.Mod{Name: "tables", Files: map[string]string{
			"Defs/Table.xml": thingXML("Tester_Table", "    <label>table</label>\n"),
			"Defs/Set.xml":   thingXML("Tester_Set", "    <building>Tester_Table</building>\n")}},
		testkit.Mod{Name: "tweaks", Files: map[string]string{
			"Patches/Table.xml": add("Tester_Table", "<statBases><Mass>0</Mass></statBases>"),
			"Patches/Stool.xml": add("Tester_Stool", "<tradeability>None</tradeability>")}})
	const why = "is haulable, but does not have an authored mass value\n\n"
	wantRoles(t, e, "Config error in Tester_Stool: "+why, "Tester_Stool", map[string]string{"tester.stools": "source", "tester.tweaks": ""})
	wantRoles(t, e, "Config error in Make_Tester_Stool: "+why, "Make_Tester_Stool", map[string]string{"tester.stools": "source"})
	wantRoles(t, e, "Config error in Tester_Table: "+why, "Tester_Table", map[string]string{"tester.tables": "mentioned", "tester.tweaks": "source"})
	wantRoles(t, e, "Config error in Tester_Set: "+why, "Tester_Set", map[string]string{"tester.tables": "mentioned", "tester.tweaks": "source"})
	wantRoles(t, e, "Config error in Tester_Table: something else is wrong\n\n", "something else", map[string]string{"tester.tables": "mentioned", "tester.tweaks": "patcher"})
	wantRoles(t, e, "Config error in Tester_Bare: same place as Tester_Unbuilt\n\n", "same place as Tester_Unbuilt", map[string]string{"tester.stools": "source"})
	wantRoles(t, e, "Config error in Tester_Bare: same place as Tester_Table\n\n", "same place as Tester_Table", map[string]string{"tester.stools": "mentioned"})
	wantRoles(t, e, "Config error in Tester_Unknown: "+why, "Tester_Unknown", map[string]string{"tester.stools": "", "tester.tables": ""})
}

// TestRule06CheckedFieldOfAPatch: a patch explains a failed def check only when it touches the very
// field that the check reads: not the same name inside a comp or an extension, not a longer name
// that begins alike, not in an operation on another def. All operations of a sequence are read. The
// game's own content patches defs too (a DLC does): it is never named (06 §3).
func TestRule06CheckedFieldOfAPatch(t *testing.T) {
	t.Parallel()
	add := func(def, field, value string) string {
		return patchXML("PatchOperationAdd", def, field, "    <value>"+value+"</value>\n")
	}
	lamps := map[string]string{}
	for _, n := range []string{"Comp", "Links", "Royal", "Late"} {
		lamps["Defs/"+n+".xml"] = thingXML("Tester_"+n, "    <description>a lamp </description>\n")
	}
	const seq = "<Patch>\n  <Operation Class=\"PatchOperationSequence\">\n    <operations>\n" +
		"      <li Class=\"PatchOperationAdd\">\n        <xpath>/Defs/ThingDef[defName=\"Tester_Late\"]</xpath>\n        <value><tickerType>Rare</tickerType></value>\n      </li>\n" +
		"      <li Class=\"PatchOperationReplace\">\n        <xpath>/Defs/ThingDef[defName=\"Tester_Late\"]/description</xpath>\n        <value><description>a late lamp </description></value>\n      </li>\n" +
		"    </operations>\n  </Operation>\n</Patch>\n"
	e := modList(t,
		testkit.Mod{Name: "Biotech", PackageID: "ludeon.rimworld.biotech", Files: map[string]string{
			"Patches/Royal.xml": add("Tester_Royal", "", "<descriptionShort>lamp</descriptionShort>")}},
		testkit.Mod{Name: "lamps", Files: lamps},
		testkit.Mod{Name: "tweaks", Files: map[string]string{
			"Patches/Comp.xml":  add("Tester_Comp", "", "<comps><li><description>glows </description></li></comps>"),
			"Patches/Links.xml": add("Tester_Links", "", "<descriptionHyperlinks><ThingDef>Tester_Comp</ThingDef></descriptionHyperlinks>"),
			"Patches/Late.xml":  seq}})
	for _, c := range []struct{ def, source string }{
		{"Tester_Comp", "tester.lamps"}, {"Tester_Links", "tester.lamps"}, {"Tester_Royal", "tester.lamps"}, {"Tester_Late", "tester.tweaks"},
	} {
		want := map[string]string{"ludeon.rimworld.biotech": "", "tester.lamps": "source", "tester.tweaks": ""}
		if c.source == "tester.tweaks" {
			want["tester.lamps"], want["tester.tweaks"] = "mentioned", "source"
		}
		wantRoles(t, e, "Config error in "+c.def+": description has trailing whitespace\n\n", c.def, want)
	}
}

// TestRule06SpaceAtTheEnd: the game's check for a description that ends with a space or a line break
// sees the text of the language in use. The def's Mod is the source when its XML or a translation it
// ships ends so; else the text comes from somewhere else and the Mod is only mentioned (06 §3).
func TestRule06SpaceAtTheEnd(t *testing.T) {
	t.Parallel()
	said := func(name, text string) map[string]string {
		return map[string]string{"Defs/Thing.xml": thingXML(name, "    <description>"+text+"</description>\n")}
	}
	told := said("Tester_Told", "A chair.")
	told["Languages/German/DefInjected/ThingDef/Things.xml"] = "<LanguageData>\n  <Tester_Told.description>Ein Stuhl. </Tester_Told.description>\n</LanguageData>\n"
	e := modList(t,
		testkit.Mod{Name: "spaced", Files: said("Tester_Spaced", "A chair.\n    ")},
		testkit.Mod{Name: "clean", Files: said("Tester_Clean", "A chair.")},
		testkit.Mod{Name: "told", Files: told})
	for _, c := range []struct{ def, pkg, role string }{
		{"Tester_Spaced", "tester.spaced", "source"},
		{"Make_Tester_Spaced", "tester.spaced", "source"},
		{"Tester_Told", "tester.told", "source"},
		{"Tester_Clean", "tester.clean", "mentioned"},
	} {
		wantRoles(t, e, "Config error in "+c.def+": description has trailing whitespace\n\n", c.def, map[string]string{c.pkg: c.role})
	}
}

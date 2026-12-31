package analyze

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// TestPatchTouches: what an operation touches below a def is read from its own XPath and value.
// The same element name deeper down, in another operation or in one for another def is not it; a
// test (PatchOperationConditional) touches nothing itself.
func TestPatchTouches(t *testing.T) {
	const gun = `<xpath>Defs/ThingDef[defName="Gun"]`
	op := func(class, body string) string { return `<Operation Class="` + class + `">` + body + `</Operation>` }
	li := func(class, body string) string { return `<li Class="` + class + `">` + body + `</li>` }
	for _, c := range []struct{ name, op, own, inside, gone string }{
		{"add a field", op("PatchOperationAdd", gun+`</xpath><value><statBases><Mass>1</Mass></statBases></value>`), "statBases", "Mass statBases", ""},
		{"add to a field", op("PatchOperationAdd", gun+`/statBases</xpath><value><Mass>1</Mass></value>`), "statBases", "Mass statBases", ""},
		{"replace a field", op("PatchOperationReplace", gun+`/label</xpath><value><label>gun</label></value>`), "label", "label", "label"},
		{"insert beside a field", op("PatchOperationInsert", gun+`/label</xpath><value><description>a gun</description></value>`), "description label", "description label", ""},
		{"replace the def", op("PatchOperationReplace", gun+`</xpath><value><ThingDef><label>gun</label></ThingDef></value>`), "label", "ThingDef label", ""},
		{"take out an item", op("PatchOperationRemove", gun+`/comps/li[@Class="A" or compClass="B/C"]</xpath>`), "comps", "comps li", "li"},
		{"a name deeper down", op("PatchOperationAdd", gun+`/comps</xpath><value><li><label>charge</label></li></value>`), "comps", "comps label li", ""},
		{"any depth", op("PatchOperationRemove", gun+`//label</xpath>`), "", "label", "label"},
		{"an attribute", op("PatchOperationAttributeSet", gun+`/graphicData/@Class</xpath><attribute>Class</attribute><value>X</value>`), "graphicData", "graphicData", ""},
		{"an extension", op("PatchOperationAddModExtension", gun+`</xpath><value><li Class="A.B"><label>x</label></li></value>`), "modExtensions", "label li", ""},
		{"a new name", op("PatchOperationSetName", gun+`/label</xpath><name>description</name>`), "description label", "description label", ""},
		{"another def", op("PatchOperationReplace", `<xpath>Defs/ThingDef[defName="Bow"]/label</xpath><value><label>bow</label></value>`), "", "", ""},
		{"all defs", op("PatchOperationRemove", `<xpath>Defs/ThingDef[contains(defName, "un")]/label</xpath>`), "label", "label", "label"},
		{"a union", op("PatchOperationRemove", gun+`/label | Defs/ThingDef[defName="Gun"]/comps</xpath>`), "comps label", "comps label", "comps label"},
		{"nested", op("PatchOperationConditional", gun+`/tools</xpath><match Class="PatchOperationSequence"><operations>`+
			li("PatchOperationAdd", gun+`</xpath><value><comps /></value>`)+li("PatchOperationRemove", gun+`/label</xpath>`)+`</operations></match>`), "comps label", "comps label", "label"},
		{"a Mod's own operation", op("Tester.PatchOperationArm", `<defName>Gun</defName><verbs><li><range>9</range></li></verbs>`), "", "defName li range verbs", ""},
	} {
		ops := ParsePatches([]byte("<Patch>" + c.op + "</Patch>"))
		if len(ops) != 1 {
			t.Fatalf("%s: %d operations", c.name, len(ops))
		}
		got := ops[0].Touches("Gun")
		show := func(m map[string]bool) string {
			maps.DeleteFunc(m, func(_ string, on bool) bool { return !on })
			return strings.Join(slices.Sorted(maps.Keys(m)), " ")
		}
		if o, i, g := show(got.Own), show(got.Inside), show(got.Gone); o != c.own || i != c.inside || g != c.gone {
			t.Errorf("%s: own %q inside %q gone %q; want %q, %q, %q", c.name, o, i, g, c.own, c.inside, c.gone)
		}
	}
	if ParsePatches([]byte("<Patch><Operation>")) != nil {
		t.Error("a broken file has operations")
	}
}

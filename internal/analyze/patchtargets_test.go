package analyze

import (
	"slices"
	"testing"
)

// 07 §6.1: a Mod's Patches XML is kept as the Defs it addresses (type, defName or Name, and
// the first field below the Def), nested operations included, each once, so suggested tags
// can tell a patch-only Mod by what it changes.
func TestRule07PatchTargetsFromXPath(t *testing.T) {
	got := xpathTargets(`Defs/ThingDef[defName="Gun_A" or defName="Gun_B"]/statBases/Mass`)
	want := []PatchTarget{{"ThingDef", "Gun_A", "statBases"}, {"ThingDef", "Gun_B", "statBases"}}
	if !slices.Equal(got, want) {
		t.Fatalf("or: %v", got)
	}
	if got := xpathTargets(`/Defs/HairDef[@Name="HairBase"]`); !slices.Equal(got, []PatchTarget{{"HairDef", "HairBase", ""}}) {
		t.Fatalf("Name attribute: %v", got)
	}
	if got := xpathTargets(`Defs/*[defName="Wall"]/graphicData/texPath`); len(got) != 1 || got[0].Key != "Wall" || got[0].Field != "graphicData" {
		t.Fatalf("any type: %v", got)
	}
	inner := &Op{XPath: `Defs/ThingDef[defName="Gun_A"]/statBases`}
	seq := &Op{ops: []*Op{inner, {XPath: `Defs/ThingDef[defName="Gun_A"]/statBases/Mass`}}, match: &Op{XPath: `Defs/GeneDef[defName="G"]`}}
	if got := patchTargets([]*Op{seq}); len(got) != 2 {
		t.Fatalf("nested, deduplicated: %v", got)
	}
}

package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/analyze"
)

// 12 §2.3: quests, scenarios and storytellers carry Under (the save keeps little of the ones
// already over); events, biomes and terrain do not, since the storyteller's record and the
// grids are read. 12 §2.2: `other` is the last category. 12 §3.4: the review counts every
// category but recipes, scenarios and other.
func TestRule12ContentUnderAndCounted(t *testing.T) {
	t.Parallel()
	for _, k := range ContentCategoryOrder {
		want := k == "quests" || k == "scenarios" || k == "storytellers"
		if got := contentUnder(k); got != want {
			t.Errorf("contentUnder(%q) = %v, want %v", k, got, want)
		}
		skip := k == "recipes" || k == "scenarios" || k == "other"
		if reviewSkip[k] != skip {
			t.Errorf("review counts %q: %v, want %v", k, !reviewSkip[k], !skip)
		}
	}
	if len(reviewSkip) != 3 {
		t.Errorf("reviewSkip %v", reviewSkip)
	}
	if ContentCategoryOrder[len(ContentCategoryOrder)-1] != "other" {
		t.Errorf("other is not last: %v", ContentCategoryOrder)
	}
}

// 12 §1.5: a typed reference matches a subclass Def when no Def of the name has the type: a
// Mod's own Def class (namespaced) derives from any referenced type; of the game's classes
// only those listed (CreepJoinerFormKindDef under PawnKindDef).
func TestRule12DefSubtype(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		typ, base string
		want      bool
	}{
		{"VFETribals.TribalResearchProjectDef", "ResearchProjectDef", true},
		{"CreepJoinerFormKindDef", "PawnKindDef", true},
		{"CreepJoinerFormKindDef", "ThingDef", false},
		{"ThingDef", "PawnKindDef", false},
	} {
		if got := defSubtype(c.typ, c.base); got != c.want {
			t.Errorf("defSubtype(%q, %q) = %v, want %v", c.typ, c.base, got, c.want)
		}
	}
}

// 12 §1.4: the game gives the Defs of one type their short hashes in defName order, each its
// own hash or, when that is taken, the next free one.
func TestRule12ShortHashCollision(t *testing.T) {
	t.Parallel()
	seen := map[uint16]string{}
	var a, b string
	for i := 0; a == ""; i++ {
		n := fmt.Sprintf("Rule12Def%d", i)
		h := defShortHash(n)
		if o, ok := seen[h]; ok && h != 0 && h != 65535 {
			a, b = min(o, n), max(o, n)
			break
		}
		seen[h] = n
	}
	h := defShortHash(a)
	got := shortHashes([]string{b, a})
	if got[h] != a || got[h+1] != b || len(got) != 2 {
		t.Fatalf("%s and %s share %d: %v", a, b, h, got)
	}
}

// 12 §1.4: the terrain the game generates at load is named from the save's Mods: rough,
// rough-hewn and smooth stone of each natural rock that is not a resource rock (own or
// inherited), attributed to the rock's ThingDef; and a carpet of every TerrainTemplateDef in
// every `Structure_…` colour, attributed to the template.
func TestRule12ImpliedTerrain(t *testing.T) {
	t.Parallel()
	bld := func(fields ...string) *analyze.DefContent {
		var cs []analyze.DefField
		for _, f := range fields {
			cs = append(cs, analyze.DefField{Name: f, Value: "True"})
		}
		return &analyze.DefContent{Fields: []analyze.DefField{{Name: "building", Children: cs}}}
	}
	all := []analyze.DefFact{
		{Type: "ThingDef", Name: "RockBase", Abstract: true, Content: bld("isNaturalRock")},
		{Type: "ThingDef", DefName: "Granite", Parent: "RockBase"},
		{Type: "ThingDef", DefName: "Marble", Content: bld("isNaturalRock")},
		{Type: "ThingDef", DefName: "MineableSteel", Parent: "RockBase", Content: bld("isResourceRock")},
		{Type: "ThingDef", DefName: "Wall"},
		{Type: "ThingDef", DefName: "Guarded", MayRequire: "absent.pkg", Content: bld("isNaturalRock")},
	}
	gt := &gridThings{all: all, byName: map[string]*analyze.DefFact{}}
	for i := range gt.all {
		if gt.all[i].Name != "" {
			gt.byName[gt.all[i].Name] = &gt.all[i]
		}
	}
	got := impliedTerrain(gt, func(string) bool { return false }, []string{"CarpetFine"}, []string{"Structure_Red", "Blue"})
	var keys []string
	for k := range got {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	want := []string{"CarpetFineRed", "Granite_Rough", "Granite_RoughHewn", "Granite_Smooth", "Marble_Rough", "Marble_RoughHewn", "Marble_Smooth"}
	if !slices.Equal(keys, want) {
		t.Fatalf("generated terrain %v, want %v", keys, want)
	}
	if got["Granite_Smooth"] != [2]string{"TerrainDef", "Granite_Smooth"} || got["CarpetFineRed"] != [2]string{"TerrainTemplateDef", "CarpetFine"} {
		t.Errorf("attribution %v", got)
	}
}

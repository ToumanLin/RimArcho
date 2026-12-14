package autotag

import (
	"slices"
	"strings"
	"testing"
)

func ids(s []Suggestion) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		out = append(out, x.ID)
	}
	return out
}

// 07 §6.1: only 19 ids are ever suggested: the 16 strong tags, Interface and Work & pawn AI
// (code-only Mods) and Framework / library; the rest of the 30 stay in the vocabulary for
// players. A weak id that leads a Mod's facts is dropped and the next allowed one takes its
// place (a faction Mod: its weapons, not Factions; a social Mod: nothing social).
func TestRule07OnlyStrongTagsSuggested(t *testing.T) {
	want := []string{"looks", "translation", "furniture", "medical", "production", "genes", "apparel", "abilities",
		"animals", "vehicles", "races", "textures", "weapons", "storage", "storyteller", "research", "ui", "work", "framework"}
	var got []string
	for _, id := range IDs {
		if Suggested(id) {
			got = append(got, id)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("suggested ids %v, want %v", got, want)
	}
	if len(IDs) != 31 || len(Names) != 31+len(Subs) {
		t.Fatalf("vocabulary: %d ids, %d names, want 31 and 31 + %d sub-tags", len(IDs), len(Names), len(Subs))
	}
	var things []Thing
	for i := 0; i < 4; i++ {
		things = append(things, Thing{Type: "ThingDef", Name: "Blade" + string(rune('A'+i)), Fields: map[string]string{"tools": ""}})
	}
	f := Facts{
		DefTypes: map[string]int{"ThingDef": 4, "FactionDef": 1, "PawnKindDef": 6},
		Things:   things,
		Factions: []Thing{{Type: "FactionDef", Name: "Pirates2"}},
	}
	if raw := ids(defSuggestions(f)); len(raw) == 0 || raw[0] != "factions" {
		t.Fatalf("faction rule: %v, want factions first before the allow-list", raw)
	}
	if got := ids(Suggest(f)); !slices.Equal(got, []string{"weapons"}) {
		t.Fatalf("faction Mod: %v, want weapons only", got)
	}
	social := Facts{DefTypes: map[string]int{"ThoughtDef": 20, "TraitDef": 6, "InteractionDef": 4, "IncidentDef": 3, "SongDef": 2}}
	for _, s := range Suggest(social) {
		if !Suggested(s.ID) {
			t.Fatalf("suggested %s", s.ID)
		}
	}
}

// 07 §6.1: a Mod with only Patches XML gets suggestions from the Defs it changes; with
// nothing to tell them by it gets none (no default such as Balance), and an id outside the
// allow-list never comes from code rules either.
func TestRule07PatchOnlyHasNoDefault(t *testing.T) {
	f := Facts{DefsPatch: true, Patched: []Patched{{Thing: Thing{Type: "ThingDef", Name: "Unknown"}, Field: "statBases"}}}
	if got := Suggest(f); len(got) != 0 {
		t.Fatalf("unresolved patches: got %v, want nothing", ids(got))
	}
	f.Patched = []Patched{
		{Thing: Thing{Type: "ThingDef", Name: "Gun_Revolver", Fields: map[string]string{"verbs": ""}}, Field: "statBases"},
		{Thing: Thing{Type: "ThingDef", Name: "Gun_Rifle", Fields: map[string]string{"verbs": ""}}, Field: "statBases"},
	}
	got := Suggest(f)
	if !slices.Equal(ids(got), []string{"weapons"}) || got[0].Why.From != "patches" || got[0].Why.N != 2 {
		t.Fatalf("weapon patches: got %+v, want weapons from patches (2)", got)
	}
	f.Patched = []Patched{
		{Thing: Thing{Type: "ThingDef", Name: "Wall"}, Field: "graphicData"},
		{Thing: Thing{Type: "ThingDef", Name: "Door"}, Field: "graphicData/texPath"},
	}
	if got := ids(Suggest(f)); !slices.Equal(got, []string{"textures"}) {
		t.Fatalf("graphics patches: got %v, want textures", got)
	}
	code := Facts{DLL: true, Harmony: [][2]string{{"Verse.DebugTools", "A"}, {"RimWorld.StatWorker", "B"}, {"Verse.TickManager", "C"}}}
	for _, s := range Suggest(code) {
		if !Suggested(s.ID) {
			t.Errorf("code rules suggested %s", s.ID)
		}
	}
}

// 07 §6.1: Interface and Work & pawn AI come only from a code-only Mod's Harmony targets and
// type names, never from Defs (a MainButtonDef or WorkTypeDef alone is not Interface or Work).
func TestRule07InterfaceAndWorkOnlyFromCode(t *testing.T) {
	defs := Facts{DefTypes: map[string]int{"MainButtonDef": 5, "PawnTableDef": 3, "WorkTypeDef": 4, "WorkGiverDef": 8}}
	for _, s := range Suggest(defs) {
		if s.ID == "ui" || s.ID == "work" {
			t.Fatalf("Defs suggested %s", s.ID)
		}
	}
	code := Facts{DLL: true, Harmony: [][2]string{{"Verse.Widgets", "ButtonText"}, {"RimWorld.MainTabWindow_Work", "DoWindowContents"}, {"RimWorld.ITab_Pawn_Gear", "FillTab"}, {"Verse.Dialog_ModSettings", "Draw"}}}
	got := Suggest(code)
	if len(got) == 0 || got[0].ID != "ui" || got[0].Why.From != "code" {
		t.Fatalf("UI-only code: got %+v, want ui from code", got)
	}
	work := Facts{DLL: true, Harmony: [][2]string{{"RimWorld.JobDriver_Haul", "MakeNewToils"}, {"RimWorld.WorkGiver_Scanner", "HasJobOnThing"}},
		Types: []string{"MyMod.JobDriver_Sort", "MyMod.WorkGiver_Sort"}}
	if got := ids(Suggest(work)); !slices.Contains(got, "work") {
		t.Fatalf("work code: got %v, want work", got)
	}
	one := Facts{DLL: true, Harmony: [][2]string{{"Verse.Widgets", "ButtonText"}, {"RimWorld.Pawn_HealthTracker", "A"}, {"RimWorld.Hediff", "B"}, {"RimWorld.Recipe_Surgery", "C"}, {"RimWorld.TendUtility", "D"}}}
	if got := ids(Suggest(one)); slices.Contains(got, "ui") {
		t.Fatalf("one UI target among many: got %v, want no ui (needs two targets)", got)
	}
}

// 07 §6.1: a Mod of only Languages is Translation; of only textures, Textures; a DLL that
// four installed Mods require (fewer than 30 Defs), or one named framework/library that one
// requires, is Framework / library, first.
func TestRule07FilesAndFramework(t *testing.T) {
	if got := ids(Suggest(Facts{Languages: true})); !slices.Equal(got, []string{"translation"}) {
		t.Fatalf("languages only: %v", got)
	}
	if got := ids(Suggest(Facts{Textures: true})); !slices.Equal(got, []string{"textures"}) {
		t.Fatalf("textures only: %v", got)
	}
	if got := ids(Suggest(Facts{Languages: true, Textures: true, DefsPatch: true})); slices.Contains(got, "translation") {
		t.Fatalf("languages with patches is not a translation: %v", got)
	}
	lib := Facts{DLL: true, Dependents: 4, DefTypes: map[string]int{"HediffDef": 2}}
	if got := ids(Suggest(lib)); len(got) == 0 || got[0] != "framework" {
		t.Fatalf("required DLL: %v", got)
	}
	named := Facts{DLL: true, Name: "Vanilla Expanded Framework", Dependents: 1}
	if got := ids(Suggest(named)); len(got) == 0 || got[0] != "framework" {
		t.Fatalf("named framework: %v", got)
	}
	if got := ids(Suggest(Facts{DLL: true, Name: "Some Library", Dependents: 0})); slices.Contains(got, "framework") {
		t.Fatalf("a library nobody requires: %v", got)
	}
	if got := ids(Suggest(Facts{Name: "XML Library", Dependents: 9, DefTypes: map[string]int{"HairDef": 3}})); slices.Contains(got, "framework") {
		t.Fatalf("no DLL is no framework: %v", got)
	}
}

// 07 §6.1: Defs decide by type (HairDef: Hair & looks; GeneDef: Genes & xenotypes) and
// ThingDefs by their parent chain and fields; a generator is not a gene; at most three
// suggestions, with the reason's count and kinds.
func TestRule07DefsByTypeAndChain(t *testing.T) {
	f := Facts{DefTypes: map[string]int{"HairDef": 12, "BeardDef": 4}}
	got := Suggest(f)
	if !slices.Equal(ids(got), []string{"looks"}) || got[0].Why.N != 16 || !slices.Equal(got[0].Why.Kinds, []string{"HairDef", "BeardDef"}) {
		t.Fatalf("hair Mod: %+v", got)
	}
	gen := Facts{DefTypes: map[string]int{"ThingDef": 3},
		Things: []Thing{{Type: "ThingDef", Name: "GeothermalGenerator2", Parent: "BuildingBase", Fields: map[string]string{"building": ""}},
			{Type: "ThingDef", Name: "ChemfuelGenerator", Parent: "BuildingBase", Fields: map[string]string{"building": ""}},
			{Type: "ThingDef", Name: "GeneralStore", Parent: "BuildingBase", Fields: map[string]string{"building": ""}}}}
	if got := ids(Suggest(gen)); slices.Contains(got, "genes") || !slices.Contains(got, "production") {
		t.Fatalf("generators: %v, want production and no genes", got)
	}
	inherit := Facts{DefTypes: map[string]int{"ThingDef": 2},
		Abstracts: map[string]Thing{"MyApparelBase": {Type: "ThingDef", Name: "MyApparelBase", Parent: "", Fields: map[string]string{"apparel": ""}}},
		Things:    []Thing{{Type: "ThingDef", Name: "Coat1", Parent: "MyApparelBase"}, {Type: "ThingDef", Name: "Coat2", Parent: "MyApparelBase"}}}
	if got := ids(Suggest(inherit)); !slices.Equal(got, []string{"apparel"}) {
		t.Fatalf("inherited apparel: %v", got)
	}
	many := Facts{DefTypes: map[string]int{"HairDef": 10, "GeneDef": 10, "AbilityDef": 10, "SongDef": 5, "IncidentDef": 10}}
	if got := Suggest(many); len(got) > MaxTags {
		t.Fatalf("got %d suggestions, at most %d", len(got), MaxTags)
	}
	if !geneOf("archite gene") || geneOf("generator") || geneOf("general") || !geneOf("generator gene") {
		t.Fatal("geneOf")
	}
}

// 07 §6.1: Ember's table holds at most MaxTags vocabulary ids per Workshop ID, most certain
// first; unknown ids and malformed lines are skipped. Every sub-tag sits under a top-level id
// and the bundled table only names ids of the vocabulary.
func TestRule07EmberTable(t *testing.T) {
	tb := ParseTable(strings.NewReader("123:guns,qol,nosuch,xenotypes,hair\nabc:guns\n456:\n789:nosuch\n"))
	if got := ids(tb.Suggest("123")); !slices.Equal(got, []string{"guns", "qol", "xenotypes"}) {
		t.Fatalf("parsed: %v", got)
	}
	if len(tb) != 1 {
		t.Fatalf("malformed lines kept: %v", tb)
	}
	if !Under("guns", "weapons") || Under("guns", "apparel") || Top("guns") != "weapons" || Top("qol") != "qol" {
		t.Fatal("guns sits under weapons")
	}
	seen := map[string]bool{}
	for _, s := range Subs {
		if seen[s.ID] || !slices.Contains(IDs, s.Parent) || slices.Contains(IDs, s.ID) {
			t.Fatalf("sub-tag %+v: duplicate, parent not top-level, or shadows a top-level id", s)
		}
		seen[s.ID] = true
	}
	b := EmberTable("")
	if len(b) < 20000 {
		t.Fatalf("bundled table: %d Mods", len(b))
	}
	for id := range b.Uses() {
		if !Valid(id) {
			t.Fatalf("bundled table names %q", id)
		}
	}
}

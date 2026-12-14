// Package autotag suggests topic tags for a Mod from its content facts (07 §6.1, 16 §2.5;
// research: docs/research/2026-12-11_auto-mod-tags.md). The tags are a fixed vocabulary;
// suggestions never become player tags by themselves. It reads nothing: callers pass the
// facts the store keeps (Def facts, Harmony targets, Patches targets, content kinds).
package autotag

import (
	"regexp"
	"sort"
	"strings"
)

// Version changes whenever a rule changes, so cached suggestions are worked out again.
const Version = 2

// IDs are the vocabulary's top-level ids in the order shown; sub-tags (Subs) sit under them.
// Every id has an English name (Names) that is also its translation key. Pawns & traits came
// with Ember's tags (ember.go) and has no rule.
var IDs = []string{
	"weapons", "apparel", "races", "genes", "factions", "animals", "mechanoids", "furniture",
	"production", "storage", "food", "medical", "research", "map", "events", "storyteller",
	"social", "pawns", "abilities", "vehicles", "looks", "work", "ui", "framework", "translation",
	"textures", "sound",
	// too often wrong to suggest (research §5.4): for players and Layer 3
	"qol", "performance", "compat", "balance",
}

// Names are the English names of the ids (the translation keys).
var Names = map[string]string{
	"weapons": "Weapons & combat", "apparel": "Apparel & armor", "races": "Races",
	"genes": "Genes & xenotypes", "factions": "Factions", "animals": "Animals",
	"mechanoids": "Mechanoids", "furniture": "Furniture & decor", "production": "Production & power",
	"storage": "Storage", "food": "Food & farming", "medical": "Medical & implants",
	"research": "Research", "map": "Map & biomes", "events": "Events & quests",
	"storyteller": "Storytellers & scenarios", "social": "Social & ideology", "pawns": "Pawns & traits",
	"abilities": "Abilities & psycasts", "vehicles": "Vehicles", "looks": "Hair & looks",
	"work": "Work & pawn AI", "ui": "Interface", "framework": "Framework / library",
	"translation": "Translation", "textures": "Textures", "sound": "Music & sound",
	"qol": "Quality of life", "performance": "Performance", "compat": "Fixes & compatibility",
	"balance": "Balance & cheats",
}

// suggested are the ids rules may suggest: the 16 tags the research measured as strong
// (§5.4), Interface and Work & pawn AI (code-only Mods only) and Framework / library. The
// rest of the vocabulary is the players' and Layer 3's (research §8, the user's answer Q5).
var suggested = map[string]bool{
	"looks": true, "translation": true, "furniture": true, "medical": true, "production": true,
	"genes": true, "apparel": true, "abilities": true, "animals": true, "vehicles": true,
	"races": true, "textures": true, "weapons": true, "storage": true, "storyteller": true,
	"research": true, "ui": true, "work": true, "framework": true,
}

// Suggested: rules may suggest id (Ember's table may suggest any id of the vocabulary).
func Suggested(id string) bool { return suggested[id] && Valid(id) }

// Valid: id is in the vocabulary.
func Valid(id string) bool { _, ok := Names[id]; return ok }

// MaxTags is how many suggestions a Mod gets at most.
const MaxTags = 3

// Thing is one Def's stored facts: defName (Name) or Name attribute (abstract), parent, and
// the content fields kept for it (category, thingClass; race, apparel, building, plant,
// verbs, tools, hidden present as "").
type Thing struct {
	Type, Name, Parent string
	Fields             map[string]string
}

// Facts are what the store knows of one Mod's content.
type Facts struct {
	PackageID                           string
	Name                                string // the Mod's name: read only for the framework rule
	DLL, DefsPatch, Languages, Textures bool
	DefTypes                            map[string]int   // non-abstract Defs by type
	Things                              []Thing          // non-abstract ThingDefs
	Abstracts                           map[string]Thing // abstract ThingDefs by Name
	Terrains                            []Thing          // non-abstract TerrainDefs
	Factions                            []Thing          // non-abstract FactionDefs
	Harmony                             [][2]string      // Harmony patch targets: type, method
	Types                               []string         // the Mod's own type names
	// Patched are the Defs of other Mods (or the game) its Patches XML changes, resolved
	// to their facts where known, with the first field each operation changes.
	Patched    []Patched
	Dependents int // other installed Mods (Lineages) that require it
}

// Patched is one Def a Patches XML operation targets.
type Patched struct {
	Thing Thing  // Type always; Name the defName; Parent and Fields when resolved
	Field string // first element after the Def in the XPath ("graphicData", "statBases")
}

// Why is the reason of a suggestion: where it comes from, how many facts and the most
// common kinds among them ("HairDef", "PawnRenderer").
type Why struct {
	From  string   `json:"from"` // defs, code, patches, files, requires
	N     int      `json:"n"`
	Kinds []string `json:"kinds,omitempty"`
}

// Suggestion is one suggested tag.
type Suggestion struct {
	ID    string  `json:"id"`
	Score float64 `json:"-"`
	Why   Why     `json:"why"`
}

// Suggest is the Mod's suggested tags, strongest first, at most MaxTags, only ids Suggested
// allows. Rules, in order:
//
//   - Defs (Layer 1): every non-abstract Def adds a weight to one id by its type (defWeights)
//     or, for ThingDefs, by its parent chain and fields (thingTag); ids that reach 1 and a
//     quarter of the strongest are kept; research, medical, work, sound and production only
//     when they reach half of it (nearly every content Mod adds a few of those).
//   - A Mod with a FactionDef that is not hidden and its own PawnKindDefs is always factions
//     (dropped while Factions is not among the suggested ids, so it cannot crowd out others).
//   - Code (Layer 2): a Mod with a DLL and no Defs is tagged by its Harmony targets and own
//     type names (codeRules); Interface and Work & pawn AI come only from this rule.
//   - Patches: a Mod with only Patches XML is tagged by the Defs it changes (as above) and
//     Textures when its operations change graphics; nothing else (no default).
//   - Files: only Languages is Translation; only textures is Textures.
//   - Framework: a DLL, and its name says framework/library/core/API with one Mod requiring
//     it, or four Mods require it and it has fewer than 30 Defs.
func Suggest(f Facts) []Suggestion {
	var out []Suggestion
	ndefs := 0
	for _, n := range f.DefTypes {
		ndefs += n
	}
	if fw, ok := Framework(f.Name, f.PackageID, f.DLL, f.Dependents, ndefs); ok {
		out = append(out, fw)
	}
	switch {
	case ndefs > 0:
		out = append(out, defSuggestions(f)...)
	case f.DLL:
		out = append(out, codeSuggestions(f)...)
	case f.DefsPatch:
		out = append(out, patchSuggestions(f)...)
	case f.Languages:
		out = append(out, Suggestion{ID: "translation", Score: 1, Why: Why{From: "files", Kinds: []string{"Languages"}}})
	case f.Textures:
		out = append(out, Suggestion{ID: "textures", Score: 1, Why: Why{From: "files", Kinds: []string{"Textures"}}})
	}
	return dedupe(out)
}

// Framework is the framework suggestion: a DLL, and the name says framework, library, core
// or API with at least one installed Mod requiring it, or four require it and it has fewer
// than 30 Defs.
func Framework(name, pkg string, dll bool, dependents, defs int) (Suggestion, bool) {
	if dll && ((frameworkName.MatchString(name+" "+pkg) && dependents >= 1) || (dependents >= 4 && defs < 30)) {
		return Suggestion{ID: "framework", Score: 1e6, Why: Why{From: "requires", N: dependents}}, true
	}
	return Suggestion{}, false
}

func dedupe(in []Suggestion) []Suggestion {
	seen := map[string]bool{}
	var out []Suggestion
	for _, s := range in {
		if seen[s.ID] || !Suggested(s.ID) {
			continue
		}
		seen[s.ID] = true
		out = append(out, s)
		if len(out) == MaxTags {
			break
		}
	}
	return out
}

var frameworkName = regexp.MustCompile(`(?i)framework|librar|\blib\b|lib$|\bcore\b|\bapi\b|prepatcher|hugslib`)

// tally adds weights per id and remembers which kinds gave them.
type tally struct {
	score map[string]float64
	n     map[string]int
	kinds map[string]map[string]int
}

func newTally() *tally {
	return &tally{score: map[string]float64{}, n: map[string]int{}, kinds: map[string]map[string]int{}}
}

func (t *tally) add(id string, w float64, kind string, n int) {
	t.score[id] += w
	t.n[id] += n
	if t.kinds[id] == nil {
		t.kinds[id] = map[string]int{}
	}
	t.kinds[id][kind] += n
}

// keep is the ids that pass the thresholds, strongest first.
func (t *tally) keep(from string, support map[string]bool) []Suggestion {
	top := 0.0
	for _, s := range t.score {
		top = max(top, s)
	}
	var out []Suggestion
	for id, s := range t.score {
		if s < 1 || s < top/4 || (support[id] && s < top/2) {
			continue
		}
		out = append(out, Suggestion{ID: id, Score: s, Why: Why{From: from, N: t.n[id], Kinds: topKinds(t.kinds[id])}})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func topKinds(m map[string]int) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool {
		if m[ks[i]] != m[ks[j]] {
			return m[ks[i]] > m[ks[j]]
		}
		return ks[i] < ks[j]
	})
	if len(ks) > 3 {
		ks = ks[:3]
	}
	return ks
}

// supporting kinds count only when they lead (research §4.1)
var supporting = map[string]bool{"research": true, "medical": true, "work": true, "sound": true, "production": true}

func defSuggestions(f Facts) []Suggestion {
	t := newTally()
	for typ, n := range f.DefTypes {
		if isThingDef(typ) || typ == "TerrainDef" {
			continue
		}
		if r, ok := defWeight(typ); ok {
			t.add(r.id, r.w*float64(n), shortType(typ), n)
		}
	}
	for _, th := range f.Things {
		if id, w, ok := thingTag(th, f.Abstracts); ok {
			t.add(id, w, "ThingDef", 1)
		}
		if strings.HasSuffix(th.Type, "ThingDef_AlienRace") {
			t.add("races", 10, "ThingDef_AlienRace", 1)
		}
	}
	for _, tr := range f.Terrains {
		id, w := terrainTag(tr)
		t.add(id, w, "TerrainDef", 1)
	}
	out := removeID(removeID(t.keep("defs", supporting), "ui"), "work") // code-only ids
	if hasFaction(f) {
		s := Suggestion{ID: "factions", Score: t.score["factions"], Why: Why{From: "defs", N: t.n["factions"], Kinds: topKinds(t.kinds["factions"])}}
		out = append([]Suggestion{s}, removeID(out, "factions")...)
	}
	return out
}

func removeID(in []Suggestion, id string) []Suggestion {
	var out []Suggestion
	for _, s := range in {
		if s.ID != id {
			out = append(out, s)
		}
	}
	return out
}

// hasFaction: a FactionDef that is not hidden, and PawnKindDefs of its own.
func hasFaction(f Facts) bool {
	if f.DefTypes["PawnKindDef"] == 0 {
		return false
	}
	for _, fa := range f.Factions {
		if v, ok := fa.Fields["hidden"]; ok && !strings.EqualFold(v, "false") {
			continue
		}
		return true
	}
	return false
}

func isThingDef(typ string) bool {
	return typ == "ThingDef" || strings.HasSuffix(typ, ".ThingDef") || strings.HasSuffix(typ, "ThingDef_AlienRace")
}

func shortType(typ string) string {
	if i := strings.LastIndexByte(typ, '.'); i >= 0 && i < len(typ)-1 {
		return typ[i+1:]
	}
	return typ
}

func patchSuggestions(f Facts) []Suggestion {
	t := newTally()
	graphics := 0
	for _, p := range f.Patched {
		if graphicField.MatchString(p.Field) {
			graphics++
		}
		var id string
		var w float64
		var ok bool
		if isThingDef(p.Thing.Type) {
			if p.Thing.Parent == "" && len(p.Thing.Fields) == 0 {
				continue // not resolved: nothing to tell it by
			}
			id, w, ok = thingTag(p.Thing, nil)
		} else if r, found := defWeight(p.Thing.Type); found {
			id, w, ok = r.id, r.w, true
		}
		if ok && id != "work" && id != "ui" {
			t.add(id, w, shortType(p.Thing.Type), 1)
		}
	}
	var out []Suggestion
	if graphics > 0 && graphics*2 >= len(f.Patched) {
		out = append(out, Suggestion{ID: "textures", Score: float64(graphics), Why: Why{From: "patches", N: graphics, Kinds: []string{"graphicData"}}})
	}
	for _, s := range t.keep("patches", supporting) {
		s.Why.From = "patches"
		out = append(out, s)
	}
	return out
}

var graphicField = regexp.MustCompile(`(?i)^(graphicData|graphic|texPath|uiIconPath|apparel/wornGraphicPath)`)

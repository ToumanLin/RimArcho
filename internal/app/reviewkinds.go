package app

import (
	"slices"

	"github.com/ToumanLin/RimArcho/internal/autotag"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// The kind of content a Mod of the playthrough review is grouped under (12 §3.1, 16 §2.11
// "By kind of content"): a top-level tag of the suggested tags' vocabulary (07 §6.1).

// ReviewKind is a Mod's one kind and how it was found.
type ReviewKind struct {
	// ID is a top-level vocabulary id, ReviewKindGame for the game and its DLC, or "" when
	// nothing tells.
	ID   string
	From string // ReviewKindTable, ReviewKindRules, ReviewKindContent; "" for the game or none
	Why  autotag.Why
	Cat  string // ReviewKindContent: the content category (ContentCategoryOrder)
}

// ReviewKindGame is the kind of Core and the DLC: each adds something of nearly everything.
const ReviewKindGame = "game"

// How a kind was found, the first that knows the Mod.
const (
	ReviewKindTable   = "table"   // the tag table's main topic for its Workshop ID
	ReviewKindRules   = "rules"   // the strongest tag worked out from its content facts
	ReviewKindContent = "content" // the category it adds most in
)

// reviewCatKind is the kind of a Mod known only by its largest content category.
var reviewCatKind = map[string]string{
	"factions": "factions", "races": "races", "animals": "animals", "mechanoids": "mechanoids", "creatures": "animals",
	"buildings": "furniture", "weapons": "weapons", "apparel": "apparel", "plants": "food", "items": "production",
	"terrain": "furniture", "research": "research", "events": "events", "quests": "events", "xenotypes": "genes",
	"culture": "social", "abilities": "abilities", "hediffs": "medical", "traits": "pawns", "appearance": "looks",
	"biomes": "map", "storytellers": "storyteller",
}

// reviewKinds answers the kinds of one review. The player's answers about suggestions
// (hidden, switched off, shown under a tag of theirs) are about tags and do not count here.
type reviewKinds struct {
	a     *App
	ix    *Index
	table autotag.Table
	mods  map[string]bool                 // the index's copies
	other map[string][]autotag.Suggestion // copies only another game has: the table alone
}

func (a *App) newReviewKinds() (*reviewKinds, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	k := &reviewKinds{a: a, ix: ix, table: autotag.EmberTable(a.emberFile()), mods: make(map[string]bool, len(ix.Mods)), other: map[string][]autotag.Suggestion{}}
	for _, m := range ix.Mods {
		k.mods[m.ID] = m.Kind != source.Official
	}
	return k, nil
}

func (k *reviewKinds) suggestions(inst string) []autotag.Suggestion {
	if _, ok := k.mods[inst]; ok {
		return k.ix.AutoTagsRaw(inst)
	}
	s, ok := k.other[inst]
	if !ok {
		if ws, err := k.a.Store.InstanceWorkshopID(inst); err == nil {
			s = k.table.Suggest(ws)
		}
		k.other[inst] = s
	}
	return s
}

// of is m's kind; its categories are counted already.
func (k *reviewKinds) of(m *ReviewMod) ReviewKind {
	if m.Game {
		return ReviewKind{ID: ReviewKindGame}
	}
	if s := k.suggestions(m.Library); len(s) > 0 {
		from := ReviewKindRules
		if s[0].Why.From == "ember" {
			from = ReviewKindTable
		}
		return ReviewKind{ID: autotag.Top(s[0].ID), From: from, Why: s[0].Why}
	}
	most, cat := 0, ""
	for _, c := range m.Cats {
		if c.Adds > most {
			most, cat = c.Adds, c.Key
		}
	}
	if id := reviewCatKind[cat]; id != "" {
		return ReviewKind{ID: id, From: ReviewKindContent, Cat: cat}
	}
	return ReviewKind{}
}

// ReviewKindCount is one kind and how many Mods it has.
type ReviewKindCount struct {
	ID string
	N  int
}

// ReviewKindCounts are the kinds of the Mods that are not functional, in the order shown:
// the most Mods first (then the vocabulary's order), the game's own, the unknown last.
func ReviewKindCounts(mods []ReviewMod) []ReviewKindCount {
	n := map[string]int{}
	for i := range mods {
		if !mods[i].Functional {
			n[mods[i].Kind.ID]++
		}
	}
	var out []ReviewKindCount
	for _, id := range autotag.IDs {
		if n[id] > 0 {
			out = append(out, ReviewKindCount{id, n[id]})
		}
	}
	slices.SortStableFunc(out, func(a, b ReviewKindCount) int { return b.N - a.N })
	for _, id := range []string{ReviewKindGame, ""} {
		if n[id] > 0 {
			out = append(out, ReviewKindCount{id, n[id]})
		}
	}
	return out
}

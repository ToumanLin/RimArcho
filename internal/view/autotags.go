package view

import (
	"sort"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/autotag"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

// Suggested tags in the interface (07 §6.1, 16 §2.5): ids, names in the player's language
// and reasons; the rules are app's and autotag's.

func init() {
	app.AutoTagLocalName = autoTagNames
}

// autoTagNames is an English vocabulary name in every bundled language: a player's tag in
// any of them means the suggestion, whatever the interface language. Read once.
func autoTagNames(en string) []string { return autoTagNameTable()[en] }

var autoTagNameTable = sync.OnceValue(func() map[string][]string {
	codes := make([]string, 0, len(l10ndata.Locales))
	for c := range l10ndata.Locales {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	out := map[string][]string{}
	for _, c := range codes {
		text := l10ndata.Locales[c]().Text
		for _, en := range autotag.Names {
			if n, ok := text[en]; ok && n != "" {
				out[en] = append(out[en], n)
			}
		}
	}
	return out
})

// AutoTagIDs are the ids that can be suggested (filter values): autotag.Listed.
func AutoTagIDs() []string { return autotag.Listed() }

// AutoTagText is a suggestion's name in the player's language.
func AutoTagText(id string) string {
	if n, ok := autotag.Names[id]; ok {
		return T(n)
	}
	return id
}

// AutoTagTop is the name of a sub-tag's top-level tag in the player's language, "" for a
// top-level one.
func AutoTagTop(id string) string {
	if p := autotag.Parent(id); p != "" {
		return AutoTagText(p)
	}
	return ""
}

// AutoTagLabel is a suggestion's name for lists of filter values: a sub-tag after its
// top-level tag's ("Quality of life › Pawn control").
func AutoTagLabel(id string) string {
	if p := autotag.Parent(id); p != "" {
		return AutoTagText(p) + " › " + AutoTagText(id)
	}
	return AutoTagText(id)
}

// AutoTagView is one suggestion as the window shows it: the name (the player's tag it is
// shown under, or the vocabulary's in the player's language) and the reason.
type AutoTagView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"` // a sub-tag's top-level id's name
	Under  string `json:"under,omitempty"`  // the player's tag adopting it puts it under
	Mapped bool   `json:"mapped,omitempty"`
	Why    string `json:"why"`
}

// AutoTagViews are a Mod's shown suggestions for the window.
func AutoTagViews(ix *app.Index, ts []app.AutoTag) []AutoTagView {
	var under func(id, tag, top string) string
	out := make([]AutoTagView, 0, len(ts))
	for _, t := range ts {
		name := t.Name
		if !t.Mapped {
			name = AutoTagText(t.ID)
		}
		v := AutoTagView{ID: t.ID, Name: name, Mapped: t.Mapped, Why: app.AutoTagWhy(t.Why, Tf)}
		if p := autotag.Parent(t.ID); p != "" {
			v.Parent = AutoTagText(p)
			if under == nil {
				under = ix.AdoptUnder()
			}
			v.Under = under(t.ID, ix.AdoptName(t.ID, name), v.Parent)
		}
		out = append(out, v)
	}
	return out
}

// autoIDs are the ids of shown suggestions.
func autoIDs(ts []app.AutoTag) []string {
	if len(ts) == 0 {
		return nil
	}
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.ID
	}
	return out
}

// AutoTagInfo is one suggestion in the Tag manager: how many Mods show it (a top-level id:
// it or one of its sub-tags), whether it is switched off, the player's tag it shows as, and a
// sub-tag's top-level id.
type AutoTagInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	N      int    `json:"n"`
	Off    bool   `json:"off,omitempty"`
	Mapped string `json:"mapped,omitempty"`
	Parent string `json:"parent,omitempty"`
	Under  string `json:"under,omitempty"` // the player's tag adopting it puts it under
}

// AutoTagInfos are the suggestions in the vocabulary's order, each top-level id followed by
// its sub-tags.
func AutoTagInfos(ix *app.Index) []AutoTagInfo {
	n := ix.AutoTagCount()
	ch := ix.AutoTagChoices()
	under := ix.AdoptUnder()
	var out []AutoTagInfo
	for _, id := range AutoTagIDs() {
		t := AutoTagInfo{ID: id, Name: AutoTagText(id), N: n[id], Off: ch.Off[id], Mapped: ch.Mapped[id], Parent: autotag.Parent(id)}
		if t.Parent != "" && t.N > 0 {
			t.Under = under(id, ix.AdoptName(id, t.Name), AutoTagText(t.Parent))
		}
		out = append(out, t)
	}
	return out
}

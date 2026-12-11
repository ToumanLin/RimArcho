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

// AutoTagIDs are the ids rules may suggest, in the vocabulary's order (filter values).
func AutoTagIDs() []string {
	var out []string
	for _, id := range autotag.IDs {
		if autotag.Suggested(id) {
			out = append(out, id)
		}
	}
	return out
}

// AutoTagText is a suggestion's name in the player's language.
func AutoTagText(id string) string {
	if n, ok := autotag.Names[id]; ok {
		return T(n)
	}
	return id
}

// AutoTagView is one suggestion as the window shows it: the name (the player's tag it is
// shown under, or the vocabulary's in the player's language) and the reason.
type AutoTagView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Mapped bool   `json:"mapped,omitempty"`
	Why    string `json:"why"`
}

// AutoTagViews are a Mod's shown suggestions for the window.
func AutoTagViews(ts []app.AutoTag) []AutoTagView {
	out := make([]AutoTagView, 0, len(ts))
	for _, t := range ts {
		name := t.Name
		if !t.Mapped {
			name = AutoTagText(t.ID)
		}
		out = append(out, AutoTagView{ID: t.ID, Name: name, Mapped: t.Mapped, Why: app.AutoTagWhy(t.Why, Tf)})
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

// AutoTagInfo is one suggestion in the Tag manager: how many Mods show it, whether it is
// switched off, and the player's tag it shows as.
type AutoTagInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	N      int    `json:"n"`
	Off    bool   `json:"off,omitempty"`
	Mapped string `json:"mapped,omitempty"`
}

// AutoTagInfos are the suggestions in the vocabulary's order.
func AutoTagInfos(ix *app.Index) []AutoTagInfo {
	n := ix.AutoTagCount()
	ch := ix.AutoTagChoices()
	var out []AutoTagInfo
	for _, id := range AutoTagIDs() {
		out = append(out, AutoTagInfo{ID: id, Name: AutoTagText(id), N: n[id], Off: ch.Off[id], Mapped: ch.Mapped[id]})
	}
	return out
}

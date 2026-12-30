package view

import (
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
)

// Tag candidates (16 §3.8): the tags the selected mods have come first (all of them, then
// some), then the rest; within each, the pinned tags (config tags.pinned), then the tags in
// use, most used first, a tag's sub-tags right after it. Each says how many of the selected mods have it.

// TagCand is one candidate tag.
type TagCand struct {
	Tag  string `json:"tag"`
	N    int    `json:"n"`    // mods of the environment that have it
	Have int    `json:"have"` // of the selected mods
	// Parent is the tag it is a sub-tag of (07 §6.1).
	Parent string `json:"parent,omitempty"`
}

// TagCandidates lists the candidates for a selection, given each selected mod's tags.
func TagCandidates(a *app.App, envID string, selected [][]string) []TagCand {
	have := map[string]int{}
	for _, tags := range selected {
		for _, t := range tags {
			have[strings.ToLower(t)]++
		}
	}
	out := []TagCand{} // none is an empty list, not null: the tag bar reads it (GitHub #47)
	add := func(t cmds.TagInfo) {
		out = append(out, TagCand{Tag: t.Tag, N: t.N, Have: min(have[strings.ToLower(t.Tag)], len(selected)), Parent: t.Parent})
	}
	list, _ := cmds.TagList(a) // the tags' own order, sub-tags after theirs
	for _, t := range list {
		add(t)
	}
	rank := func(c TagCand) int {
		switch {
		case c.Have > 0 && c.Have == len(selected):
			return 0
		case c.Have > 0:
			return 1
		}
		return 2
	}
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	return out
}

// PinnedTags: config tags.pinned, split on ASCII and fullwidth commas.
func PinnedTags(a *app.App) []string { return cmds.PinnedTagList(a) }

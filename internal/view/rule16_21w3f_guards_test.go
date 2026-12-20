package view

import (
	"slices"
	"testing"
)

// 16 §2.1: Mod library's sub-entries are, in order, All mods, Updates, Add a subscription,
// Search files and Texture optimisation (last). Mod options belongs to Game config.
func TestRule1621w3fLibrarySubEntries(t *testing.T) {
	SetLang("en")
	want := []string{PageLibrary, PageChanges, PageSubscribe, PageSearch, PageTextures}
	for _, g := range Nav(0, nil, nil) {
		for _, it := range g.Items {
			if it.ID != PageLibrary {
				continue
			}
			var got []string
			for _, k := range it.Kids {
				got = append(got, k.ID)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("Mod library sub-entries %v, want %v", got, want)
			}
			return
		}
	}
	t.Fatal("no Mod library entry in the sidebar")
}

package loadout

import (
	"slices"
	"testing"
)

// 07 §4.1: a list is written with its missing entries unchanged and an Instance the game
// cannot register right now as its packageId (the fallback); once that Mod is back the
// entry heals into its Instance.
func TestRule07TokensKeepAbsentModsAndHeal(t *testing.T) {
	r := reg()
	l := List{{Instance: "core"}, {Missing: "Gone.Mod"}, {Instance: "deleted"}, {Missing: "brrainz.harmony"}}
	got := r.Tokens(l, func(id string) string { return map[string]string{"deleted": "tester.deleted"}[id] })
	if want := []string{"ludeon.rimworld", "Gone.Mod", "tester.deleted", "brrainz.harmony"}; !slices.Equal(got, want) {
		t.Fatalf("tokens %v, want %v", got, want)
	}
	h := r.Heal(l)
	if h[3] != (Entry{Instance: "ws-h"}) || h[1].Missing != "Gone.Mod" || l[3].Missing != "brrainz.harmony" {
		t.Fatalf("heal: %+v (from %+v)", h, l)
	}
}

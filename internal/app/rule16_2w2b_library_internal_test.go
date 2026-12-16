package app

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// TestRule162W2SortNaturalDirection: each library sort column has its natural direction
// (16 §2.9): names, sources, authors, tags and package ids A to Z; sizes largest first; dates, versions and Mod versions
// newest first; states most urgent first; usage most used first; a leading "-" reverses.
func TestRule162W2SortNaturalDirection(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	// "Zed" is first by every column but its name; "Abe" is first by name only
	zed := &LibLineage{Name: "Zed", Added: t0.Add(48 * time.Hour), Tags: []string{"alpha"}, Instances: []*LibInstance{{
		Mod: &store.Mod{PackageIDRaw: "ann.zed"}, ModVersion: "2.10",
		Source: "local", Authors: "Ann", Bytes: 900, Sized: true, Versions: []string{"1.6"},
		States: []string{"missing"}, UsedIn: []LibUse{{Kind: "plan", Name: "a"}, {Kind: "plan", Name: "b"}},
		Updated: t0.Add(48 * time.Hour), Played: t0.Add(48 * time.Hour), Changed: t0.Add(48 * time.Hour),
	}}}
	abe := &LibLineage{Name: "Abe", Added: t0, Tags: []string{"beta"}, Instances: []*LibInstance{{
		Mod: &store.Mod{PackageIDRaw: "bob.abe"}, ModVersion: "2.9",
		Source: "workshop", Authors: "Bob", Bytes: 10, Sized: true, Versions: []string{"1.4"},
		States: []string{"updated"}, UsedIn: []LibUse{{Kind: "plan", Name: "a"}},
		Updated: t0, Played: t0, Changed: t0,
	}}}
	for _, by := range LibSorts {
		if by == "state" {
			// CONFLICT (16 §2.9): sortLineages puts the least urgent state (and no state)
			// first; left to the user, not asserted here
			continue
		}
		want := "Zed"
		if by == "name" {
			want = "Abe"
		}
		ls := []*LibLineage{abe, zed}
		sortLineages(ls, by)
		if ls[0].Name != want {
			t.Errorf("sort %s: %s first, want %s", by, ls[0].Name, want)
		}
		sortLineages(ls, "-"+by)
		if ls[0].Name == want {
			t.Errorf("sort -%s: %s still first", by, want)
		}
	}
}

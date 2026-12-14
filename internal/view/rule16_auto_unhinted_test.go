package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 16 §2.5: autotag:<id> (suggested tags) works when typed but is never offered: completion
// neither completes the key nor its values, and the filter panel has no autotag group.
func TestRule16AutoFilterUnhinted(t *testing.T) {
	for _, q := range []string{"autotag:we", "autot", "aut", "autotag:"} {
		if got := CompleteQuery(q, nil); got != "" && got != "hor:" {
			t.Fatalf("CompleteQuery(%q) = %q: autotag offered", q, got)
		}
		if got := CompleteLibrary(q, &app.Library{}); got != "" && got != "hor:" {
			t.Fatalf("CompleteLibrary(%q) = %q: autotag offered", q, got)
		}
	}
	res := &app.LibResult{Facets: []app.LibFacet{{Key: "autotag", Values: []app.LibFacetValue{{Value: "guns", Count: 1}}}, {Key: "source", Values: []app.LibFacetValue{{Value: "workshop", Count: 1}}}}}
	for _, g := range libraryGroups(&app.Library{}, res) {
		if g.Key == "autotag" {
			t.Fatal("the filter panel offers autotag")
		}
	}
	items := []Item{{Auto: []string{"guns"}}, {Auto: []string{"hair"}}}
	if got := ParseQuery("autotag:weapons").Filter(items, MatchFacts{}); len(got) != 1 || got[0] != 0 {
		t.Fatal("typed autotag:weapons no longer matches a Mod suggested Guns")
	}
}

package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 16 §2.5: auto:<id> (suggested tags) works when typed but is never offered: completion
// neither completes the key nor its values, and the filter panel has no auto group.
func TestRule16AutoFilterUnhinted(t *testing.T) {
	for _, q := range []string{"auto:we", "aut", "auto:"} {
		if got := CompleteQuery(q, nil); got != "" && got != "hor:" {
			t.Fatalf("CompleteQuery(%q) = %q: auto offered", q, got)
		}
		if got := CompleteLibrary(q, &app.Library{}); got != "" && got != "hor:" {
			t.Fatalf("CompleteLibrary(%q) = %q: auto offered", q, got)
		}
	}
	res := &app.LibResult{Facets: []app.LibFacet{{Key: "auto", Values: []app.LibFacetValue{{Value: "guns", Count: 1}}}, {Key: "source", Values: []app.LibFacetValue{{Value: "workshop", Count: 1}}}}}
	for _, g := range libraryGroups(&app.Library{}, res) {
		if g.Key == "auto" {
			t.Fatal("the filter panel offers auto")
		}
	}
	items := []Item{{Auto: []string{"guns"}}, {Auto: []string{"hair"}}}
	if got := ParseQuery("auto:weapons").Filter(items, MatchFacts{}); len(got) != 1 || got[0] != 0 {
		t.Fatal("typed auto:weapons no longer matches a Mod suggested Guns")
	}
}

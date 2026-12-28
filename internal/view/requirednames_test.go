package view

import (
	"fmt"
	"testing"
)

// TestRequiredNamesShort: 16 §2.4: a missing dependency names a dozen of the Mods that need it
// and counts the rest, which "Show which" lists.
func TestRequiredNamesShort(t *testing.T) {
	need := func(k int) []Need {
		var out []Need
		for i := range k {
			out = append(out, Need{Target: "brrainz.harmony", Text: fmt.Sprintf("M%d needs Harmony", i), RequiredBy: []ModOwner{{ID: fmt.Sprint(i), Name: fmt.Sprintf("M%d", i)}}})
		}
		return out
	}
	folds := func(n Need) (k int) {
		for _, a := range n.Actions {
			if a.Kind == ActFold {
				k++
			}
		}
		return
	}
	got := mergeDependencies(nil, need(1080))
	if len(got) != 1 || got[0].Why != "Required by: M0, M1, M2, M3, M4, M5, M6, M7, M8, M9, M10, M11 and 1068 more" || len(got[0].Parts) != 1080 || folds(got[0]) != 1 {
		t.Fatalf("%d items, %q, %d parts, %d folds", len(got), got[0].Why, len(got[0].Parts), folds(got[0]))
	}
	if got := mergeDependencies(nil, need(3)); got[0].Why != "Required by: M0, M1, M2" || folds(got[0]) != 0 {
		t.Fatalf("%q, %d folds", got[0].Why, folds(got[0]))
	}
}

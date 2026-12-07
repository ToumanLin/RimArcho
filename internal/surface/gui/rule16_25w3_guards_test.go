//go:build windows || cgo

package gui

import (
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.5 "Sorting rules": a rule change drops the board, so the next read brings findings,
// row icons and the badge for the new rule, and it does not sort the list.
func TestRule1625W3RuleChangeRereadsWithoutSorting(t *testing.T) {
	view.SetLang("en")
	e, api, _ := fixture(t)
	e.MustRun("enable", "pkg:brrainz.harmony")
	names := func(b *Board) []string {
		var out []string
		for _, it := range b.Cols[view.Active] {
			out = append(out, it.Name)
		}
		return out
	}
	before := api.Board()
	order := names(before)
	if i, j := slices.Index(order, "Harmony"), slices.Index(order, "Alpha"); i < 0 || j < 0 || i > j {
		t.Fatalf("fixture order %v", order)
	}
	if _, err := api.SaveRule(0, RuleSpec{Kind: "after", A: "pkg:brrainz.harmony", B: "pkg:tester.a"}); err != nil {
		t.Fatal(err)
	}
	api.mu.Lock()
	dropped := api.board == nil
	api.mu.Unlock()
	if !dropped {
		t.Fatal("the rule change kept the old board")
	}
	after := api.Board()
	if got := names(after); !slices.Equal(got, order) {
		t.Fatalf("the rule change sorted: %v -> %v", order, got)
	}
}

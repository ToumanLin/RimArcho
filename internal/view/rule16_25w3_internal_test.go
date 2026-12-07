package view

import "testing"

// 16 §2.5 "Rows" (§5): status icons appear only on Mods in actionable Can it run items, so
// they agree with the count; an item that is not counted (and not a hint, a dismissed item
// or a last-run error) marks no row.
func TestRule1625W3RowIconsOnlyForActionableItems(t *testing.T) {
	n := &Needs{Items: []Need{
		{Counted: true, Status: StatusWarn, Mods: []string{"a"}},
		{Counted: false, Status: StatusWarn, Mods: []string{"c"}},
	}}
	indexNeeds(n)
	if n.Status["a"] != StatusWarn || n.Count != 1 {
		t.Fatalf("actionable row: status %v count %d", n.Status, n.Count)
	}
	if n.Status["c"] != StatusNone || len(n.Reasons["c"]) != 0 {
		t.Fatalf("a row outside every actionable item has an icon: %v %v", n.Status, n.Reasons["c"])
	}
}

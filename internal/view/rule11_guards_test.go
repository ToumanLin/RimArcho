package view

import (
	"slices"
	"testing"
)

// 11 §2.2 "Who adds": the list editor's "get with Steam" after a sort subscribes every Mod
// it gets but adds to the list only those that are not recommended replacements (the
// replace step swaps those in).
func TestRule11GetWithSteamAddsNoReplacements(t *testing.T) {
	t.Parallel()
	f := sortFixes{
		get:   []SortStepItem{{Change: "get", Name: "Missing", WorkshopID: "1001"}, {Change: "get", Name: "Better", Old: "Original", WorkshopID: "1002"}},
		wsIDs: []string{"1001", "1002"},
	}
	s := f.step(StepSubscribe)
	if !slices.Equal(s.WorkshopIDs, []string{"1001", "1002"}) {
		t.Fatalf("subscribed: %v", s.WorkshopIDs)
	}
	if !slices.Equal(s.AddIDs, []string{"1001"}) {
		t.Fatalf("added: %v, want only the Mod that is no replacement", s.AddIDs)
	}
}

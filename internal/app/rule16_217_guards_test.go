package app

import (
	"slices"
	"testing"
)

// 16 §2.17 "what is counted": the largest contributors are the five Mods with the most VRAM,
// then the five with the most RAM, each Mod once.
func TestRule16217FiveLargestByVRAMThenRAM(t *testing.T) {
	var top []TopMod
	for _, r := range []struct {
		ref       string
		ram, vram int64
	}{
		{"a", 1, 100}, {"b", 2, 90}, {"c", 3, 80}, {"d", 4, 70}, {"e", 5, 60}, {"f", 6, 50},
		{"g", 900, 1}, {"h", 800, 2}, {"i", 700, 3}, {"j", 600, 4}, {"k", 7, 5},
	} {
		top = append(top, TopMod{Ref: r.ref, RAMHigh: r.ram, VRAMHigh: r.vram})
	}
	var got []string
	for _, m := range topLoadCostMods(top) {
		got = append(got, m.Ref)
	}
	// VRAM: a b c d e; RAM: g h i j k (k has 7, more than f)
	want := []string{"a", "b", "c", "d", "e", "g", "h", "i", "j", "k"}
	if !slices.Equal(got, want) {
		t.Fatalf("largest contributors %v, want %v", got, want)
	}
}

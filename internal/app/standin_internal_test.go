package app

import "testing"

// The folder that stands in for a pack's copy is the one the game registers first: by name
// without case, as NTFS lists Mods/ ("a2" before "B1", which a byte order would reverse).
func TestStandInSortsWithoutCase(t *testing.T) {
	ps := []ModsCopy{{Name: "B1"}, {Name: "a2"}, {Name: "A2"}}
	sortStandIns(ps)
	if ps[0].Name != "A2" || ps[1].Name != "a2" || ps[2].Name != "B1" {
		t.Fatalf("order: %v %v %v", ps[0].Name, ps[1].Name, ps[2].Name)
	}
}

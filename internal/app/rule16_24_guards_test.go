package app

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// 16 §2.4 "Memory": a stored estimate belongs to its Game Config, game version, list and
// scan snapshot (memoryKey); another game version is another key, so it is estimated anew.
func TestRule1624MemoryKeyFollowsGameVersion(t *testing.T) {
	st := &LoadoutState{Ix: &Index{Env: &env.Environment{ID: "e1"}}, MM: "1.6"}
	k16 := memoryKey(st)
	st.MM = "1.7"
	if memoryKey(st) == k16 {
		t.Fatal("a 1.7 game reuses the 1.6 estimate")
	}
	st.MM = "1.6"
	if memoryKey(st) != k16 {
		t.Fatal("the key is not stable")
	}
	st.Ix.Env = &env.Environment{ID: "e2"}
	if memoryKey(st) == k16 {
		t.Fatal("another Game Config reuses the estimate")
	}
}

package store

// Guards for 08 §2.1 rules that had no test of their own (docs/prune/rules/08.tsv).

import (
	"path/filepath"
	"testing"
)

// 08 §2.1: rule IDs only increase and are never reused after a deletion; a restored rule
// keeps its ID; an edit keeps the ID and creation time; rules are global, whatever
// environment asks.
func TestRule08RuleIDsNeverReused(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "rimarcho.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	add := func(kind string) int64 {
		t.Helper()
		id, err := s.AddRule("e1", &UserRule{Kind: kind, A: "L1", B: "L2", Created: fixed})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	if a, b := add("after"), add("before"); a != 1 || b != 2 {
		t.Fatalf("ids %d %d", a, b)
	}
	rules, _ := s.Rules("e1")
	removed := *rules[1]
	if ok, err := s.RemoveRule("e1", 2); !ok || err != nil {
		t.Fatalf("remove: %v %v", ok, err)
	}
	if id := add("top"); id != 3 {
		t.Fatalf("after removing r:2 the next rule is r:%d, want r:3", id)
	}
	if err := s.RestoreRule(&removed); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.UpdateRule(&UserRule{ID: 1, Kind: "bottom", A: "L1"}); !ok || err != nil {
		t.Fatalf("update: %v %v", ok, err)
	}
	other, err := s.Rules("another-environment")
	if err != nil || len(other) != 3 {
		t.Fatalf("rules seen from another environment: %d %v", len(other), err)
	}
	if other[0].ID != 1 || other[0].Kind != "bottom" || !other[0].Created.Equal(fixed) || other[1].ID != 2 || other[1].Kind != "before" {
		t.Fatalf("rules %+v %+v", other[0], other[1])
	}
}

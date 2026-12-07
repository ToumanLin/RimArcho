package store

// Wave-3 guards (w3-03-217-full) for 03 rows whose guard was judged by reading
// (docs/prune/rules/03.tsv).

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// 03 §6.2: removing the current Game Config makes a sibling of the same installation
// current first, else the first remaining one by name.
func TestRule03RemovingCurrentPrefersSibling(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "rimarcho.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cur := &env.Environment{ID: "cur", Name: "Middle", GameRoot: t.TempDir(), CreatedAt: time.Unix(1, 0)}
	if err := s.InsertEnv(cur); err != nil {
		t.Fatal(err)
	}
	for _, e := range []*env.Environment{
		{ID: "other", Name: "Alpha", GameRoot: t.TempDir(), CreatedAt: time.Unix(2, 0)},
		{ID: "sib", GameID: cur.GameID, Name: "Zulu", UserDataRoot: "sibling-data", CreatedAt: time.Unix(3, 0)},
	} {
		if err := s.InsertEnv(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetCurrentEnv(cur.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteEnv(cur.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.CurrentEnv(); err != nil || got == nil || got.ID != "sib" {
		t.Fatalf("current after removal: %+v %v, want the sibling Zulu", got, err)
	}
	if err := s.SetCurrentEnv("sib"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteEnv("sib"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.CurrentEnv(); err != nil || got == nil || got.ID != "other" {
		t.Fatalf("current after the last sibling: %+v %v, want Alpha", got, err)
	}
}

// 03 §2.1: on a Lineage merge differing notes are joined with a blank line, and a user rule
// that the merge makes identical to an earlier one is dropped (its note kept on the earlier).
func TestRule03MergeJoinsNotesAndDedupesRules(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "rimarcho.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetNote("", "lx", "x note")
	s.SetNote("", "ly", "y note")
	at := time.Unix(1, 0)
	for _, r := range []*UserRule{
		{Kind: "after", A: "lx", B: "lz", Note: "first", Created: at},
		{Kind: "after", A: "ly", B: "lz", Note: "second", Created: at},
	} {
		if _, err := s.AddRule("", r); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := s.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{"ly": "lx"}
	if err := rewriteLineages(tx, m); err != nil {
		t.Fatal(err)
	}
	if err := mergePlayerData(tx, m); err != nil {
		t.Fatal(err)
	}
	if err := mergeRules(tx, m); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	all, err := s.PlayerDataAll("")
	if err != nil {
		t.Fatal(err)
	}
	if x := all["lx"]; x == nil || x.Note != "x note\n\ny note" {
		t.Fatalf("notes after merge: %+v", x)
	}
	rules, err := s.Rules("")
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || rules[0].A != "lx" || rules[0].Note != "first\n\nsecond" {
		t.Fatalf("rules after merge: %d %+v", len(rules), rules)
	}
}

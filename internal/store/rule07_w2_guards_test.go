package store

// Wave-2 guards for 07 rules that were kept as text (docs/prune/rules/07.tsv).

import (
	"path/filepath"
	"strings"
	"testing"
)

// 07 §6.1: when Lineages merge (mergePlayerData), the kept Lineage's alias and category
// win, else the merged one's; both notes are kept.
func TestRule07MergePlayerDataKeptWins(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "rimarcho.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// The merged Lineage's data is stored first: only the kept-first rule makes X's category win.
	s.SetAlias("", "ly", "Y alias")
	s.SetCategory("ly", "content")
	s.SetNote("", "ly", "y note")
	s.SetCategory("lx", "library")
	s.SetNote("", "lx", "x note")
	tx, err := s.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := mergePlayerData(tx, map[string]string{"ly": "lx"}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	all, err := s.PlayerDataAll("")
	if err != nil {
		t.Fatal(err)
	}
	x := all["lx"]
	if x == nil || x.Alias != "Y alias" || x.Category != "library" || !strings.Contains(x.Note, "x note") || !strings.Contains(x.Note, "y note") {
		t.Fatalf("kept Lineage after merge: %+v", x)
	}
	if all["ly"] != nil {
		t.Fatalf("merged Lineage keeps data: %+v", all["ly"])
	}
}

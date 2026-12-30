package store

import (
	"path/filepath"
	"slices"
	"testing"
)

// 17 §7.3 "Caching": the index generation (archo_index_gen) advances on writes to exactly
// game, environment, source, lineage, instance, snapshot, lineage_data, lineage_tag,
// tag_color, auto_tag and auto_tag_hide (the player's answers to suggested tags, 07 §6.1),
// through triggers on each, and OpenSession installs none of them itself.
func TestRule17IndexTriggerTables(t *testing.T) {
	want := []string{"auto_tag", "auto_tag_hide", "environment", "game", "instance", "lineage", "lineage_data", "lineage_tag", "snapshot", "source", "tag_color", "tag_parent"}
	path := filepath.Join(t.TempDir(), "archo.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.DB.Query(`SELECT DISTINCT tbl_name FROM sqlite_master WHERE type='trigger' AND name LIKE 'archo_ix_%' ORDER BY tbl_name`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var n string
		rows.Scan(&n)
		got = append(got, n)
	}
	rows.Close()
	if !slices.Equal(got, want) {
		t.Errorf("index triggers on %v, want %v", got, want)
	}
	if _, err := s.DB.Exec(`DROP TRIGGER archo_ix_tag_color_insert`); err != nil {
		t.Fatal(err)
	}
	r, err := OpenSession(path)
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name='archo_ix_tag_color_insert'`).Scan(&n)
	if n != 0 {
		t.Error("OpenSession installed an index trigger: it writes nothing")
	}
}

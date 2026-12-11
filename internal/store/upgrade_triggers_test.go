package store

import (
	"path/filepath"
	"slices"
	"testing"
)

// 04 §4 (upgrades): an upgrade step that installs the index triggers (37 → 38) installs them
// only for the tables its schema has. The tables a later step creates (auto_tag and
// auto_tag_hide, 48 → 49) get theirs when Open finishes; asking for them at 37 → 38 made
// every database older than schema 38 fail to open ("no such table: main.auto_tag").
func TestUpgradeTriggersOnlyExistingTables(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "archo.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tx, err := s.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// the shape at 37 → 38: no suggested-tag tables yet, no index triggers
	if _, err := tx.Exec(`DROP TABLE auto_tag; DROP TABLE auto_tag_hide`); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(`SELECT name FROM sqlite_master WHERE type='trigger' AND name LIKE 'archo!_ix!_%' ESCAPE '!'`)
	if err != nil {
		t.Fatal(err)
	}
	var trig []string
	for rows.Next() {
		var n string
		rows.Scan(&n)
		trig = append(trig, n)
	}
	rows.Close()
	for _, n := range trig {
		if _, err := tx.Exec(`DROP TRIGGER ` + n); err != nil {
			t.Fatal(err)
		}
	}
	have, err := existingIndexTables(tx)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(have, "auto_tag") || slices.Contains(have, "auto_tag_hide") || len(have) != len(indexTables)-2 {
		t.Fatalf("existing tables %q", have)
	}
	if _, err := tx.Exec(indexTriggerSQLFor(have)); err != nil {
		t.Fatalf("the upgrade step's triggers: %v", err)
	}
	if _, err := tx.Exec(`SAVEPOINT all_tables`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(indexTriggerSQL()); err == nil {
		t.Fatal("every table's triggers installed without the suggested-tag tables; the test proves nothing")
	}
}

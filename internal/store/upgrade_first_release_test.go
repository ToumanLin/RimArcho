package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// 04 §4 (upgrades): a database of the first public release (schema 29) upgrades through every
// step to SchemaVersion and ends with the tables, indexes, triggers and columns a fresh
// database has. testdata/schema29.sql is the schema RimArcho 1.0.0 created, so a step that
// assumes a table only a later step adds (the 37 → 38 triggers on auto_tag) fails here.
func TestUpgradeFirstReleaseToCurrent(t *testing.T) {
	t.Parallel()
	ddl, err := os.ReadFile(filepath.Join("testdata", "schema29.sql"))
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(t.TempDir(), "archo.db")
	db, err := sql.Open("sqlite", old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatal("schema 29:", err)
	}
	if _, err := db.Exec(`INSERT INTO meta(key, value) VALUES('schema_version', ?)`, fmt.Sprint(FirstReleaseSchema)); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s, err := Open(old)
	if err != nil {
		t.Fatal("upgrade from schema 29:", err)
	}
	defer s.Close()
	if v := s.Meta("schema_version"); v != fmt.Sprint(SchemaVersion) {
		t.Fatalf("schema after upgrade = %s, want %d", v, SchemaVersion)
	}
	fresh, err := Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	got, want := schemaShape(t, s.DB), schemaShape(t, fresh.DB)
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("upgraded database lacks %s", w)
		}
	}
	for _, g := range got {
		if !slices.Contains(want, g) {
			t.Errorf("upgraded database has %s, a fresh one does not", g)
		}
	}
}

// schemaShape lists every object (type and name) and every table column of db, sorted.
func schemaShape(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT type, name, tbl_name FROM sqlite_master WHERE name NOT LIKE 'sqlite!_%' ESCAPE '!'`)
	if err != nil {
		t.Fatal(err)
	}
	var out, tables []string
	for rows.Next() {
		var typ, name, tbl string
		if err := rows.Scan(&typ, &name, &tbl); err != nil {
			t.Fatal(err)
		}
		out = append(out, typ+" "+name)
		if typ == "table" {
			tables = append(tables, name)
		}
	}
	rows.Close()
	for _, tbl := range tables {
		cols, err := db.Query(`SELECT name FROM pragma_table_info(?)`, tbl)
		if err != nil {
			t.Fatal(err)
		}
		for cols.Next() {
			var c string
			cols.Scan(&c)
			out = append(out, "column "+tbl+"."+c)
		}
		cols.Close()
	}
	slices.Sort(out)
	return out
}

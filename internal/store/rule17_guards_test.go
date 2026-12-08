package store

import (
	"path/filepath"
	"testing"
)

// 17 §1: the database is SQLite in WAL mode with synchronous=NORMAL, so archo.exe,
// RimArcho.exe and their child processes share one database.
func TestRule17WALAndSynchronousNormal(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var mode string
	if err := s.DB.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode %q %v, want wal", mode, err)
	}
	var sync int
	if err := s.DB.QueryRow("PRAGMA synchronous").Scan(&sync); err != nil || sync != 1 {
		t.Fatalf("synchronous %d %v, want 1 (NORMAL)", sync, err)
	}
}

package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// A session connects to the data folder's database and never makes one: the window left open
// after an uninstall made the deleted folder again with an empty archo.db in it (VM round 13,
// finding 2).
func TestRule17OpenSessionMakesNoDatabase(t *testing.T) {
	t.Parallel()
	home := filepath.Join(t.TempDir(), "gone")
	path := filepath.Join(home, "archo.db")
	if s, err := store.OpenSession(path); err == nil {
		_ = s.SetMeta("k", "v")
		s.Close()
		t.Error("a session opened without a database")
	}
	if _, err := os.Stat(home); err == nil {
		t.Error("the data folder was made again")
	}
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := store.OpenSession(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.SetMeta("k", "v"); err != nil || s.Meta("k") != "v" {
		t.Fatalf("the session does not write: %v", err)
	}
}

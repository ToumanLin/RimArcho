package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// rule04FreePages opens a new database holding keep MiB of live data and free MiB of freed
// pages.
func rule04FreePages(t *testing.T, keep, free int) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	fill := `WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c WHERE x < ?)
		INSERT INTO rule04_blob(k, b) SELECT ?, zeroblob(65536) FROM c`
	for _, q := range []string{`CREATE TABLE rule04_blob(k TEXT, b BLOB)`} {
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB.Exec(fill, keep*16, "keep"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(fill, free*16, "free"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`DELETE FROM rule04_blob WHERE k='free'`); err != nil {
		t.Fatal(err)
	}
	return s
}

// 04 §4.2: automatic maintenance runs VACUUM only with at least 16 MiB of free pages, or
// at least 1 MiB that is at least 20% of the database; a manual compact always runs it.
func TestRule04VacuumThresholds(t *testing.T) {
	t.Parallel()
	plenty := func(string) int64 { return 1 << 40 }
	for _, c := range []struct {
		name       string
		keep, free int
		auto, want bool
	}{
		{"2 MiB free of 2", 0, 2, true, true},
		{"2 MiB free of 14 (under 20%)", 12, 2, true, false},
		{"under 1 MiB free", 0, 0, true, false},
		{"17 MiB free of 87 (under 20%)", 70, 17, true, true},
		{"manual, under 1 MiB free", 0, 0, false, true},
	} {
		s := rule04FreePages(t, c.keep, c.free)
		r, err := s.Maintain(context.Background(), store.MaintenanceOptions{Now: time.Now(), Automatic: c.auto, FreeSpace: plenty})
		if err != nil || r.Vacuumed != c.want {
			t.Errorf("%s: vacuumed %v (%v), want %v", c.name, r.Vacuumed, err, c.want)
		}
	}
}

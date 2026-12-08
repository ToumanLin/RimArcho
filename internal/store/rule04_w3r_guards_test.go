package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 04 §4.2: VACUUM needs free space of twice the database's pages plus 64 MiB; a manual
// run short of it is refused with the space it needs.
func TestRule04VacuumNeedsTwicePagesPlus64MiB(t *testing.T) {
	e := testkit.New(t)
	s := e.App.Store
	testkit.MaintenanceHistory(t, s, "history", 20, 1000, 220)
	var pages, size int64
	if err := s.DB.QueryRow(`PRAGMA page_count`).Scan(&pages); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow(`PRAGMA page_size`).Scan(&size); err != nil {
		t.Fatal(err)
	}
	need := 2*pages*size + 64<<20
	_, err := s.Maintain(context.Background(), store.MaintenanceOptions{Now: time.Now(), FreeSpace: func(string) int64 { return need - 1 }})
	var ns *store.NeedSpaceError
	if !errors.As(err, &ns) || ns.Need != need {
		t.Fatalf("free %d: %v, want a need of %d", need-1, err, need)
	}
}

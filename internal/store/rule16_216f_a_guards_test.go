package store_test

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule162161FALeaseTakenOverAfter15Min: A10 a running process's maintenance lease is
// taken over once it is 15 min old (16 §2.16.1).
func TestRule162161FALeaseTakenOverAfter15Min(t *testing.T) {
	e := testkit.New(t)
	s := e.App.Store
	now := time.Now()
	for _, c := range []struct {
		age  time.Duration
		busy bool
	}{{15*time.Minute - time.Second, true}, {15 * time.Minute, false}} {
		lease := now.Add(-c.age).UTC().Format(time.RFC3339) + " " + strconv.Itoa(os.Getpid())
		if _, err := s.DB.Exec(`INSERT INTO meta(key,value) VALUES('maintenance:lease',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, lease); err != nil {
			t.Fatal(err)
		}
		_, err := s.Maintain(context.Background(), store.MaintenanceOptions{Now: now, DryRun: true})
		if busy := errors.Is(err, store.ErrMaintenanceBusy); busy != c.busy || !busy && err != nil {
			t.Fatalf("lease %v old (busy %v): %v", c.age, c.busy, err)
		}
	}
}

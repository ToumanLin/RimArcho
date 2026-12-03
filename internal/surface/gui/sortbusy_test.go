//go:build windows || cgo

package gui

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// A sort that meets another writer holding the database past busy_timeout (a check or a
// scan saving its results, 9-14 s on a large library) waits, says so, and sorts; before,
// it was refused after 5 s with "database is locked (5) (SQLITE_BUSY)" (16 §6).
func TestSortWaitsForAnotherWriter(t *testing.T) {
	e, api, events := fixture(t)
	e.MustRun("move", "pkg:tester.a", "--to", "1") // Core after Alpha: the sort has work
	c, err := e.ChildApp()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	tx, err := c.Store.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS hold_writer(x)`); err != nil {
		t.Fatal(err)
	}
	// The writer lets go once the window was told the sort waits (or after 30 s): a fixed
	// hold raced the sort's own work under the race detector, which sometimes reached its
	// write late enough to find the database free.
	waited := make(chan bool, 1)
	go func() {
		defer tx.Rollback()
		limit := time.After(30 * time.Second)
		for {
			select {
			case ev := <-events:
				if strings.HasPrefix(ev, "launch-wait ") && strings.Contains(ev, "finish saving") {
					waited <- true
					return
				}
			case <-limit:
				waited <- false
				return
			}
		}
	}()
	o, err := api.Run(view.ListSort)
	if err != nil {
		t.Fatal(err)
	}
	if !<-waited {
		t.Fatal("the window was not told the sort waits for another writer")
	}
	if len(o.Refused) != 0 || !o.Undo {
		t.Fatalf("%+v", o)
	}
}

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
	const hold = 5500 * time.Millisecond
	go func() { time.Sleep(hold); tx.Rollback() }()
	start := time.Now()
	o, err := api.Run(view.ListSort)
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Refused) != 0 || !o.Undo || took < hold {
		t.Fatalf("after %v: %+v", took, o)
	}
	waited := false
	for len(events) > 0 {
		if ev := <-events; strings.HasPrefix(ev, "launch-wait ") && strings.Contains(ev, "finish saving") {
			waited = true
		}
	}
	if !waited {
		t.Fatal("the window was not told the sort waits for another writer")
	}
}

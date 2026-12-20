//go:build windows || cgo

package gui

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.5, §4.1: the editor date filter and compact details describe the
// same installed copy. A later unchanged scan does not reset the date.
// Filtering a list and clearing it never edits the load order.
func TestRule16LocalUpdateInvestigation(t *testing.T) {
	t.Parallel()
	e, api, events := fixture(t)
	e.Advance(48 * time.Hour)
	m := testkit.Sample("tester.a", "Alpha")
	m.Deps = []string{"brrainz.harmony"}
	m.Files["Defs/changed.xml"] = "<Defs/>"
	e.WriteMod(filepath.Join(e.Workshop, "1001"), m)
	e.MustRun("scan")
	at := e.Now()
	e.Advance(48 * time.Hour)
	e.MustRun("scan")
	read := func(n uint64) []view.Item {
		t.Helper()
		api.Workspace(n)
		r := environmentResult(t, events, n)
		if r.Error != "" || r.Stale || r.Board == nil {
			t.Fatalf("workspace: %s, stale=%t", r.Error, r.Stale)
		}
		return r.Board.Cols[view.Active]
	}
	rows := read(1)
	date := at.In(e.App.Loc).Format(time.DateOnly)
	filtered, err := api.BarFilter("updated:"+date+".."+date, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Rows[1]) != 1 || len(filtered.Rows[0]) != 0 {
		t.Fatalf("wrong scope: %v", filtered.Rows)
	}
	item := rows[filtered.Rows[1][0]]
	if item.Name != "Alpha" || item.LocalUpdated != at.Unix() {
		t.Fatalf("selected %s at %d, want Alpha at %d", item.Name, item.LocalUpdated, at.Unix())
	}
	d, err := api.Detail(item.ID, false, false, false)
	if err != nil || d == nil || d.LocalUpdated != item.LocalUpdated {
		t.Fatalf("details and row disagree: %v", err)
	}
	all, err := api.BarFilter("", nil, false)
	if err != nil || len(all.Rows[1]) != len(rows) {
		t.Fatalf("clear: %v", err)
	}
	if !slices.EqualFunc(rows, read(2), func(a, b view.Item) bool { return a.ID == b.ID }) {
		t.Fatal("filter changed the active load order")
	}
}

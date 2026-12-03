//go:build windows || cgo

package gui

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// A history row goes to the state it showed, even when another window or the CLI added a
// step after the rows were read: counting steps from the top would land one off (07 §3.3).
func TestHistoryRowAfterTheStackChanged(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	start := names(api.Board().Cols[view.Active])
	e.MustRun("enable", "pkg:tester.b")
	e.MustRun("disable", "pkg:tester.a")
	api.Board()
	rows, err := api.History()
	if err != nil {
		t.Fatal(err)
	}
	var oldest *view.HistItem // the state before the first edit
	for i, h := range rows {
		if h.Kind == "undo" {
			oldest = &rows[i]
		}
	}
	if oldest == nil || oldest.Steps != 2 {
		t.Fatalf("rows: %+v", rows)
	}
	e.MustRun("enable", "pkg:tester.a") // another window edits meanwhile
	if _, err := api.HistoryGo(oldest.Steps, 0); err != nil {
		t.Fatal(err)
	}
	if got := names(api.Board().Cols[view.Active]); got != start {
		t.Fatalf("went to %q, the row showed %q", got, start)
	}

	// The row's step was undone elsewhere: nothing moves, the player reads the rows again.
	rows, _ = api.History()
	var redo *view.HistItem
	for i, h := range rows {
		if h.Kind == "redo" && h.Steps == -1 {
			redo = &rows[i]
		}
	}
	if redo == nil {
		t.Fatalf("rows: %+v", rows)
	}
	e.MustRun("redo")
	before := names(api.Board().Cols[view.Active])
	api.historyShown = rows // the page still shows the rows read before the redo
	if _, err := api.HistoryGo(redo.Steps, 0); err == nil {
		t.Fatal("a row whose step moved still went somewhere")
	}
	if got := names(api.Board().Cols[view.Active]); got != before {
		t.Fatalf("refused but moved: %q, was %q", got, before)
	}
}

// An edit goes to the list the page shows: when the CLI switched the current plan after
// the page read it, the edit is refused instead of landing in the other plan, and the next
// one (after the page reads the board again) goes through (16 §2.5).
func TestEditAfterCLIPlanSwitch(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.MustRun("plan", "new", "other")
	e.MustRun("plan", "use", "default")
	if p := api.Board().St.Plan.Name; p != "default" {
		t.Fatalf("board plan %q", p)
	}
	e.MustRun("plan", "use", "other") // another window, before the click
	enabled := func(plan string) bool {
		p, err := e.App.FindPlan(plan)
		if err != nil {
			t.Fatal(err)
		}
		ws, err := e.App.Store.Workspace(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		st, _ := e.App.Loadout()
		return strings.Contains(ws.Entries, st.Ix.OwnCopy("tester.b").ID)
	}
	_, err := api.Toggle(int(view.Inactive), nil, []string{"pkg:tester.b"})
	if err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("edit after the switch: %v", err)
	}
	if enabled("other") || enabled("default") {
		t.Fatal("the refused edit changed a list")
	}
	if p := api.Board().St.Plan.Name; p != "other" {
		t.Fatalf("board plan %q", p)
	}
	if _, err := api.Toggle(int(view.Inactive), nil, []string{"pkg:tester.b"}); err != nil {
		t.Fatal(err)
	}
	if !enabled("other") || enabled("default") {
		t.Fatal("the edit after reading the board again went elsewhere")
	}
}

//go:build windows || cgo

package gui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// historyRows reads the workspace as the page does (Workspace, then its event) and
// returns the history rows it was sent.
func historyRows(t *testing.T, api *API, events chan string, request uint64) []view.HistItem {
	t.Helper()
	api.Workspace(request)
	r := environmentResult(t, events, request)
	if r.Error != "" || r.Stale {
		t.Fatalf("workspace: %+v", r)
	}
	return r.History
}

// A history row goes to the state it showed, even when another window or the CLI added a
// step after the rows were read: counting steps from the top would land one off (07 §3.3).
// The page goes there from History and compare (UseOrder with the step's own row).
func TestHistoryRowAfterTheStackChanged(t *testing.T) {
	t.Parallel()
	e, api, events := fixture(t)
	start := names(api.Board().Cols[view.Active])
	e.MustRun("enable", "pkg:tester.b")
	e.MustRun("disable", "pkg:tester.a")
	rows := historyRows(t, api, events, 1)
	var oldest *view.HistItem // the state before the first edit
	for i, h := range rows {
		if h.Kind == "undo" {
			oldest = &rows[i]
		}
	}
	if oldest == nil || oldest.Steps != 2 || oldest.Step == 0 {
		t.Fatalf("rows: %+v", rows)
	}
	e.MustRun("enable", "pkg:tester.a") // another window edits meanwhile
	if _, err := api.UseOrder(app.CompareUndo, oldest.Step); err != nil {
		t.Fatal(err)
	}
	if got := names(api.Board().Cols[view.Active]); got != start {
		t.Fatalf("went to %q, the row showed %q", got, start)
	}

	// The row's step was redone elsewhere: nothing moves, the player reads the rows again.
	rows = historyRows(t, api, events, 2)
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
	if _, err := api.UseOrder(app.CompareRedo, redo.Step); err == nil {
		t.Fatal("a row whose step moved still went somewhere")
	}
	if got := names(api.Board().Cols[view.Active]); got != before {
		t.Fatalf("refused but moved: %q, was %q", got, before)
	}

	// No such step: refused, never counted from the top.
	if _, err := api.UseOrder(app.CompareUndo, 5e9); err == nil || !strings.Contains(err.Error(), "history changed") {
		t.Fatalf("a step no row showed: %v", err)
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

// The same when the CLI switched the Game Config: until the window picks one itself it
// follows the stored current one, so the edit would land in a list it never showed.
func TestEditAfterCLIGameConfigSwitch(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	other := filepath.Join(e.Root, "Other", "RimWorld")
	e.WriteFile(filepath.Join(other, "RimWorldWin64.exe"), "")
	e.WriteFile(filepath.Join(other, "Version.txt"), "1.6.4633 rev1261\n")
	e.MustRun("env", "add", "second", "--game", other, "--user-data", filepath.Join(e.Root, "SecondData"))
	main := api.Board().St
	if main.Ix.Env.Name != "main" {
		t.Fatalf("board Game Config %q", main.Ix.Env.Name)
	}
	lists := func() string {
		rows, err := e.App.Store.DB.Query(`SELECT plan_id, entries FROM workspace ORDER BY plan_id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var id int64
			var entries string
			rows.Scan(&id, &entries)
			out = append(out, entries)
		}
		return strings.Join(out, "\n")
	}
	e.MustRun("env", "use", "second") // the CLI, before the click
	before := lists()
	_, err := api.Toggle(int(view.Inactive), nil, []string{"pkg:tester.b"})
	if err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("edit after the Game Config switch: %v", err)
	}
	if after := lists(); after != before {
		t.Fatalf("the refused edit changed a list:\n%s\nwas\n%s", after, before)
	}
	if b := api.Board().St; b.Ix.Env.Name != "second" {
		t.Fatalf("board Game Config %q", b.Ix.Env.Name)
	}
}

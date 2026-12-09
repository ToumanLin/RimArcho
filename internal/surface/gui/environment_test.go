//go:build windows || cgo

package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func environmentResult(t *testing.T, events <-chan string, request uint64) *EnvironmentResult {
	t.Helper()
	timeout := time.After(30 * time.Second)
	for {
		select {
		case event := <-events:
			if !strings.HasPrefix(event, "environment ") {
				continue
			}
			var r EnvironmentResult
			if err := json.Unmarshal([]byte(strings.TrimPrefix(event, "environment ")), &r); err != nil {
				t.Fatal(err)
			}
			if r.Request == request {
				restoreCols(r.Board)
				return &r
			}
		case <-timeout:
			t.Fatal("no Game Config result")
		}
	}
}

// An in-flight switch may finish preparing links, but cannot publish its destination
// after the player picked another game (16 §3.1).
func TestEnvironmentLatePreparationCannotSelectOldGame(t *testing.T) {
	t.Parallel()
	e, api, events := fixture(t)
	game := e.OtherGame("Other", "1.6.4633 rev1261")
	e.MustRun("env", "add", "other", "--game", game, "--saves", "own")
	other, _ := e.App.Store.EnvByName("other")
	config, err := os.ReadFile(filepath.Join(e.UserData, "Config", "ModsConfig.xml"))
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(other.UserDataRoot, "Config", "ModsConfig.xml"), string(config))
	entered, release := make(chan struct{}), make(chan struct{})
	var enterOnce, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	e.App.GameProbe = func(root string) *app.GameRun {
		if root == game {
			enterOnce.Do(func() { close(entered); <-release })
		}
		return nil
	}
	if !api.UseEnv(1, "other") {
		t.Fatal("switch did not start")
	}
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("switch never prepared destination")
	}
	if !api.UseEnv(2, "main") {
		t.Fatal("second switch was refused")
	}
	// Reading the current page is independent of the slow destination preparation.
	read := make(chan *Board, 1)
	go func() { read <- api.Board() }()
	select {
	case b := <-read:
		if b.EnvName != "main" {
			t.Fatalf("premature destination %s", b.EnvName)
		}
	// A held mutex blocks until unblock, so a generous bound still catches it; a slow
	// CI runner needed over 1 s for the read itself.
	case <-time.After(5 * time.Second):
		unblock()
		t.Fatal("preparation held the page mutex")
	}
	unblock()
	first := environmentResult(t, events, 1)
	if !first.Stale {
		t.Fatalf("old result was published: %+v", first)
	}
	last := environmentResult(t, events, 2)
	if last.Stale || last.Error != "" || last.Board.EnvName != "main" {
		t.Fatalf("latest result: %+v", last)
	}
	current, _ := e.App.Store.CurrentEnv()
	if current.Name != "main" {
		t.Fatalf("old result selected %s", current.Name)
	}
}

func TestEnvironmentOutOfOrderRequestsAndQueuedWork(t *testing.T) {
	t.Parallel()
	_, api, events := fixture(t)
	api.environment.gate.Lock()
	api.UseEnv(2, "main")
	// A lower client sequence arriving later cannot replace a newer request.
	api.UseEnv(1, "missing")
	if r := environmentResult(t, events, 1); !r.Stale {
		t.Fatalf("older request: %+v", r)
	}
	api.environment.gate.Unlock()
	if r := environmentResult(t, events, 2); r.Stale || r.Error != "" || r.Board.EnvName != "main" {
		t.Fatalf("latest request: %+v", r)
	}
}

func TestHomeApplyReturnsPreparedWorkspace(t *testing.T) {
	t.Parallel()
	_, api, events := fixture(t)
	board := api.Board()
	if !api.HomeApply(1, view.RowPlan, "main", board.St.Plan.ID, "") {
		t.Fatal("apply did not start")
	}
	result := environmentResult(t, events, 1)
	if result.Error != "" || result.Stale || result.Board == nil || result.Shell.Plan == nil || result.Shell.Plan.ID != board.St.Plan.ID {
		t.Fatalf("apply result: %+v", result)
	}
	if !api.Workspace(2) {
		t.Fatal("workspace did not start")
	}
	refreshed := environmentResult(t, events, 2)
	if refreshed.Error != "" || refreshed.Stale || refreshed.Board.EnvName != "main" || refreshed.Shell.Plan.ID != board.St.Plan.ID {
		t.Fatalf("workspace result: %+v", refreshed)
	}
}

// Siblings must publish their own environment and plan through the normal GUI API.
func TestEnvironmentSiblingSwitch(t *testing.T) {
	t.Parallel()
	e, api, events := fixture(t)
	e.MustRun("env", "add", "sibling", "--game", e.Game, "--saves", "own")
	sibling, err := e.App.Store.EnvByName("sibling")
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"sibling", "main", "sibling"} {
		request := uint64(i + 1)
		if !api.UseEnv(request, name) {
			t.Fatal("switch refused")
		}
		result := environmentResult(t, events, request)
		if result.Error != "" || result.Stale || result.Board.EnvName != name {
			t.Fatalf("switch: %+v", result)
		}
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		if st.Ix.Env.Name != name {
			t.Fatalf("cached Game Config %s, want %s", st.Ix.Env.Name, name)
		}
		if name == "sibling" && st.Plan.ID != e.App.Store.CurrentPlanID(sibling.ID) {
			t.Fatal("sibling inherited another plan")
		}
	}
}

func init() { keepBoards = true }

// restoreCols gives a board decoded from an event Go's own columns: the page receives them
// as places in the Mod table (boardwire.go), which a test reads back from the boards the
// package keeps.
func restoreCols(b *Board) {
	if b == nil || b.BoardWire == nil {
		return
	}
	tables.Lock()
	defer tables.Unlock()
	for i := len(tables.byBoard) - 1; i >= 0; i-- {
		e := tables.byBoard[i]
		if e.all != nil && e.w.Table == b.Table && e.w.Dis == b.Dis && len(e.w.On) == len(b.On) && len(e.w.Stage) == len(b.Stage) {
			if b.Board == nil {
				b.Board = &view.Board{}
			}
			b.Cols = e.all.Cols
			return
		}
	}
}

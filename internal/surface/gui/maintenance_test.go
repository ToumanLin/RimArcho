//go:build windows || cgo

package gui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func TestMaintenanceWaitsForGUIIdle(t *testing.T) {
	for _, kind := range []string{"game", "scan", "analyze", "task", "page-lock", "closed", "load-cost", "texture-read", "files"} {
		t.Run(kind, func(t *testing.T) {
			e, api, _ := fixture(t)
			switch kind {
			case "game":
				e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 1} }
			case "scan", "analyze":
				api.busy[kind] = true
			case "task":
				id := api.tasks.Begin("test", "test", nil)
				defer api.tasks.Finish(id, app.TaskDone, "")
			case "page-lock":
				api.mu.Lock()
				defer api.mu.Unlock()
			case "closed":
				api.needsClosed = true
			case "load-cost":
				api.costMeasure.page.Loading = true
			case "texture-read":
				api.texMeasure.page = &view.TexturePage{Loading: true}
			case "files":
				api.filesMu.Lock()
				defer api.filesMu.Unlock()
			}
			start := time.Now()
			api.maintenanceCycle(context.Background())
			if time.Since(start) > time.Second {
				t.Fatal("idle check waited on foreground")
			}
			if e.App.Store.Meta(store.MaintenanceLastKey) != "" {
				t.Fatal("ran while not idle")
			}
		})
	}
}

func TestMaintenanceYieldsAndPageDoesNotWait(t *testing.T) {
	e, api, _ := fixture(t)
	testkit.MaintenanceHistory(t, e.App.Store, "old", 20, 1000, 220)
	entered, release, yielded := make(chan struct{}), make(chan struct{}), make(chan struct{}, 1)
	api.maintenanceYield = func() { yielded <- struct{}{} }
	e.App.FreeSpace = func(string) int64 { close(entered); <-release; return 1 << 40 }
	done := make(chan struct{})
	go func() { api.maintenanceCycle(context.Background()); close(done) }()
	// On failure, unblock the worker parked in FreeSpace and wait for it before the store
	// and the temp dir go (cleanups run last-registered first).
	var released bool
	t.Cleanup(func() {
		if !released {
			close(release)
		}
		<-done
	})
	// Pruning the history before VACUUM is slow under -race on a starved runner: the
	// bound is only against a hang. A cycle that ends without reaching VACUUM fails at once.
	select {
	case <-entered:
	case <-done:
		t.Fatal("maintenance ended without reaching vacuum")
	case <-time.After(time.Minute):
		t.Fatal("maintenance did not reach vacuum")
	}
	// A page blocked by maintenance would wait until release, which comes only after
	// this read: the bound catches that without timing a cold read on a slow runner.
	board := make(chan string, 1)
	go func() { board <- api.Board().Error }()
	select {
	case msg := <-board:
		if msg != "" {
			t.Fatal(msg)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("maintenance blocked page")
	}
	id := api.tasks.Begin("test", "foreground", nil)
	defer api.tasks.Finish(id, app.TaskDone, "")
	// The worker is paused before VACUUM while the idle monitor cancels it.
	select {
	case <-yielded:
	case <-time.After(time.Minute):
		t.Fatal("the idle monitor did not cancel for the foreground task")
	}
	released = true
	close(release)
	select {
	case <-done:
	case <-time.After(time.Minute):
		t.Fatal("did not yield")
	}
	if e.App.Store.Meta(store.MaintenanceLastKey) != "" {
		t.Fatal("cancelled pass marked complete")
	}
}

func TestManualCompactUsesMaintenanceAndIgnoresPeriodAndTasks(t *testing.T) {
	e, api, _ := fixture(t)
	ids := testkit.MaintenanceHistory(t, e.App.Store, "manual", 8, 20, 30)
	if _, err := api.runSettingTask(e.App, "", view.TaskVacuum, []string{"db", "vacuum", "--dry-run"}); err != nil {
		t.Fatal(err)
	}
	if f, _ := e.App.Store.SnapshotFiles(ids[0]); f == nil {
		t.Fatal("GUI dry run deleted data")
	}
	e.App.Store.SetMeta(store.MaintenanceLastKey, e.Now().Format(time.RFC3339))
	id := api.tasks.Begin("test", "other work", nil)
	defer api.tasks.Finish(id, app.TaskDone, "")
	text, err := api.runSettingTask(e.App, "", view.TaskVacuum, []string{"db", "vacuum"})
	if err != nil || !strings.HasPrefix(text, "Database compacted") || !strings.Contains(text, " freed") || !strings.Contains(text, " · now ") {
		t.Fatalf("manual: %s %v", text, err)
	}
	if f, _ := e.App.Store.SnapshotFiles(ids[0]); f != nil {
		t.Fatal("manual only vacuumed")
	}
}

// Leaving a page while it measures must not leave it Loading: the cancelled worker publishes
// nothing, and a Loading page would keep maintenance waiting for the rest of the session.
func TestLeavingMidMeasureEndsLoading(t *testing.T) {
	_, api, _ := fixture(t)
	api.costMeasure.page.Loading = true
	api.Leave("plans")
	if api.costMeasure.page.Loading {
		t.Fatal("load cost still Loading after leaving the page")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	api.texMeasure.request = 5
	api.texMeasure.page = &view.TexturePage{Loading: true}
	api.settleTextureMeasure(ctx, 4) // an older request: the page is not its own
	if !api.texMeasure.page.Loading {
		t.Fatal("an older cancelled read ended a newer request's Loading")
	}
	api.settleTextureMeasure(context.Background(), 5) // not cancelled: it publishes its own end
	if !api.texMeasure.page.Loading {
		t.Fatal("a live read's Loading was ended")
	}
	api.settleTextureMeasure(ctx, 5)
	if api.texMeasure.page.Loading {
		t.Fatal("texture read still Loading after it was cancelled")
	}
}

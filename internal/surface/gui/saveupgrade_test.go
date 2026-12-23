//go:build windows || cgo

package gui

import (
	"context"
	"os"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/savefile"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// outdatedSave writes a save with a stored read of the parser before this one.
func outdatedSave(t *testing.T, e *testkit.Env) {
	t.Helper()
	p := e.WriteSave("Landing.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld"}, ModTime: e.Now().Add(-time.Hour)})
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.App.Store.PutSaveCache(&store.SaveCache{Path: env.PathKey(p), Size: fi.Size(), MTime: fi.ModTime().UnixNano(),
		Parser: savefile.ParserVersion - 1, Facts: []byte("{}")}); err != nil {
		t.Fatal(err)
	}
}

// 12 §1.7: the idle upgrade of saves an older parser read does not start beside a running
// game, a task, the Saves pages' own reading or database maintenance, and is due again
// then. With nothing to upgrade it starts no child process.
func TestRule12UpgradeWaitsForIdle(t *testing.T) {
	for _, kind := range []string{"game", "task", "list", "saves-run", "saves-reader", "maintenance", "nothing", "idle"} {
		t.Run(kind, func(t *testing.T) {
			e, api, _ := fixture(t)
			if kind != "nothing" {
				outdatedSave(t, e)
			}
			runs := 0
			api.saves.upgrader = func(context.Context) error { runs++; return nil }
			switch kind {
			case "game":
				e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 1} }
			case "task":
				id := api.tasks.Begin("test", "test", nil)
				defer api.tasks.Finish(id, app.TaskDone, "")
			case "list":
				api.mu.Lock()
				defer api.mu.Unlock()
			case "saves-run":
				api.saves.stop = func() {}
				defer func() { api.saves.stop = nil }()
			case "saves-reader": // a listing or a Play review
				api.saves.read.mu.Lock()
				defer api.saves.read.mu.Unlock()
			case "maintenance":
				api.idlePass.Lock()
				defer api.idlePass.Unlock()
			}
			finished := api.saveUpgradeCycle(context.Background())
			wantRuns, wantFinished := 0, false
			switch kind {
			case "nothing":
				wantFinished = true
			case "idle":
				wantRuns, wantFinished = 1, true
			}
			if runs != wantRuns || finished != wantFinished {
				t.Fatalf("runs %d finished %v, want %d %v", runs, finished, wantRuns, wantFinished)
			}
		})
	}
}

// 12 §1.7: a running upgrade is ended when the player's own work starts, and is due again.
func TestRule12UpgradeYields(t *testing.T) {
	e, api, _ := fixture(t)
	outdatedSave(t, e)
	started := make(chan struct{})
	api.saves.upgrader = func(ctx context.Context) error {
		close(started)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Minute):
			t.Error("the upgrade was not ended")
			return nil
		}
	}
	done := make(chan bool, 1)
	go func() { done <- api.saveUpgradeCycle(context.Background()) }()
	select {
	case <-started:
	case finished := <-done:
		t.Fatalf("no upgrade ran (finished %v)", finished)
	}
	id := api.tasks.Begin("test", "foreground", nil)
	defer api.tasks.Finish(id, app.TaskDone, "")
	if <-done {
		t.Fatal("an upgrade that yielded counts as finished")
	}
}

// 16 §2.16.1 A21: the first pass comes 30 s after the window is ready, then one a minute
// until one finishes; none after it.
func TestRule162161SaveUpgradeTimes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var passes atomic.Int32
		go saveUpgradePasses(t.Context(), func(context.Context) bool { return passes.Add(1) == 3 })
		for _, step := range []struct {
			wait time.Duration
			want int32
		}{{29 * time.Second, 0}, {time.Second, 1}, {59 * time.Second, 1}, {time.Second, 2}, {time.Minute, 3}, {time.Hour, 3}} {
			time.Sleep(step.wait)
			synctest.Wait()
			if n := passes.Load(); n != step.want {
				t.Fatalf("after %s more: %d passes, want %d", step.wait, n, step.want)
			}
		}
	})
}

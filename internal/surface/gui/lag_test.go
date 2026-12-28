//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestLagAnalyzeOneAtATime: 19 §10 and 16 §2.4: "analyse" runs `archo lag <save> --deep` as
// the window's own task, refuses a second analysis while one runs and without a save, and
// says when it ended with a "lag" event.
func TestLagAnalyzeOneAtATime(t *testing.T) {
	t.Parallel()
	_, api, events := fixture(t)
	got, release := make(chan string, 2), make(chan struct{})
	api.LagChild = func(_ context.Context, exe, home, env, save string, _ func(app.LagStep)) error {
		got <- save
		<-release
		return nil
	}
	if err := api.LagAnalyze(""); err == nil {
		t.Fatal("an analysis without a save started")
	}
	if err := api.LagAnalyze("Colony"); err != nil {
		t.Fatal(err)
	}
	if s := <-got; s != "Colony" {
		t.Fatalf("analysed %q", s)
	}
	if err := api.LagAnalyze("Colony"); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("a second analysis: %v", err)
	}
	close(release)
	for deadline := time.After(10 * time.Second); ; {
		select {
		case ev := <-events:
			if strings.HasPrefix(ev, "lag ") {
				if !strings.Contains(ev, `"ok":true`) {
					t.Fatalf("event %s", ev)
				}
				if err := api.LagAnalyze("Colony"); err != nil {
					t.Fatalf("after the end: %v", err)
				}
				<-got
				return
			}
		case <-deadline:
			t.Fatal("no lag event")
		}
	}
}

// TestRule19LagStepsAndWindowClose: a running analysis shows its step on its task (the
// task page's numbered steps and its line) and tells the card with a "lag-step" event; the
// window's close stops it, and with it the test run and its game, rather than leave them
// running unseen (19 §10, 16 §2.16).
func TestRule19LagStepsAndWindowClose(t *testing.T) {
	t.Parallel()
	_, api, events := fixture(t)
	stepped, ended := make(chan struct{}), make(chan error, 1)
	api.LagChild = func(ctx context.Context, _, _, _, _ string, step func(app.LagStep)) error {
		step(app.LagLoad)
		close(stepped)
		<-ctx.Done()
		ended <- ctx.Err()
		return ctx.Err()
	}
	if err := api.LagAnalyze("Colony"); err != nil {
		t.Fatal(err)
	}
	<-stepped
	for deadline := time.After(10 * time.Second); ; {
		select {
		case ev := <-events:
			if !strings.HasPrefix(ev, "lag-step ") {
				continue
			}
			if !strings.Contains(ev, `"step":"load"`) {
				t.Fatalf("event %s", ev)
			}
		case <-deadline:
			t.Fatal("no lag-step event")
		}
		break
	}
	var row *view.TaskRow
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		for _, r := range api.Tasks().Rows {
			if r.Kind == view.TaskLag && len(r.Steps) == 4 && r.Steps[1].State == app.ItemRun {
				row = &r
			}
		}
		if row != nil {
			break
		}
	}
	if row == nil {
		t.Fatal("the task does not show the step under way")
	}
	if row.Steps[0].State != app.ItemOK || row.Steps[2].State != app.ItemWait || !strings.Contains(row.Line, "Colony") {
		t.Fatalf("task row %+v", *row)
	}
	api.tasks.Close()
	select {
	case err := <-ended:
		if err == nil {
			t.Fatal("the analysis was not stopped")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("closing the window left the analysis running")
	}
}

// TestRule19LagStop: a running analysis stops on the player's word, from its card (LagStop)
// or its task (the task's Stop, labelled Stop: one run, no "rest"): the test run and its
// game end, the task ends stopped rather than failed, and the "lag" event says stopped so
// the status line does not report a failure (19 §10).
func TestRule19LagStop(t *testing.T) {
	t.Parallel()
	_, api, events := fixture(t)
	running, ended := make(chan struct{}), make(chan error, 1)
	api.LagChild = func(ctx context.Context, _, _, _, _ string, step func(app.LagStep)) error {
		step(app.LagLoad)
		close(running)
		<-ctx.Done()
		ended <- ctx.Err()
		return errors.New("exit status 1") // the child killed with its game
	}
	if err := api.LagStop(); err != nil { // nothing running: nothing to do
		t.Fatal(err)
	}
	if err := api.LagAnalyze("Colony"); err != nil {
		t.Fatal(err)
	}
	<-running
	var stop *view.TaskAct
	for _, r := range api.Tasks().Rows {
		if r.Kind == view.TaskLag {
			for _, a := range r.Acts {
				if a.ID == "stop" {
					stop = &a
				}
			}
		}
	}
	if stop == nil || stop.Label != "Stop" {
		t.Fatalf("the running task offers no Stop: %+v", stop)
	}
	if err := api.LagStop(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("Stop left the analysis running")
	}
	for deadline := time.After(10 * time.Second); ; {
		select {
		case ev := <-events:
			if !strings.HasPrefix(ev, "lag ") {
				continue
			}
			if !strings.Contains(ev, `"stopped":true`) || strings.Contains(ev, `"error"`) {
				t.Fatalf("event %s", ev)
			}
		case <-deadline:
			t.Fatal("no lag event")
		}
		break
	}
	for _, r := range api.Tasks().Rows {
		if r.Kind == view.TaskLag && r.State != app.TaskStopped {
			t.Fatalf("task state %s, want stopped", r.State)
		}
	}
}

// TestPerfReportSharesLoadout: Game performance and Can it run's rail read the open list under
// the page lock, as an automatic check's timer does (go test -race; CI 2026-12-28).
func TestPerfReportSharesLoadout(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.MustRun("scan")
	api.Needs()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 20 {
			api.mu.Lock()
			_, err := api.a.LoadoutSnapshot()
			api.mu.Unlock()
			if err != nil {
				t.Error(err)
			}
		}
	}()
	for range 5 {
		if _, err := api.PerfReport(); err != nil {
			t.Error(err)
		}
		api.NeedsRail()
	}
	<-done
}

// TestPerfReportNewestSave: 16 §2.4.1: a save that comes (back) into the folder is the one
// Game performance offers at its next opening, though Diagnostics' own read was kept from
// before it (Linux round 13, finding 16: not until a restart).
func TestPerfReportNewestSave(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	e.MustRun("scan")
	if r, err := api.PerfReport(); err != nil || r.Save != "" {
		t.Fatalf("without a save: %+v, %v", r, err)
	}
	e.WriteSave("Back.rws", testkit.SaveSpec{})
	r, err := api.PerfReport()
	if err != nil || r.Save != "Back" {
		t.Fatalf("after the save came back: %+v, %v", r, err)
	}
}

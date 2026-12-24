//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// recordEvent waits for the next event named name.
func recordEvent(t *testing.T, events chan string, name string) string {
	t.Helper()
	for deadline := time.After(10 * time.Second); ; {
		select {
		case ev := <-events:
			if rest, ok := strings.CutPrefix(ev, name+" "); ok {
				return rest
			}
		case <-deadline:
			t.Fatalf("no %s event", name)
		}
	}
}

// TestRule16RecordTask: Mod options' button records the settings windows as the window's
// own task (16 §2.9), one at a time: a "record-step" event names the window, the page read
// meanwhile says a recording runs, and a "record" event says how it ended.
func TestRule16RecordTask(t *testing.T) {
	t.Parallel()
	_, api, events := fixture(t)
	all, release := make(chan bool, 2), make(chan struct{})
	api.RecordChild = func(_ context.Context, _, _, _ string, again bool, step func(app.RecordStep)) error {
		step(app.RecordStep{Phase: app.RecordWindow, N: 2, Of: 7, Name: "Alpha"})
		all <- again
		<-release
		return nil
	}
	if err := api.RecordSettings(true); err != nil {
		t.Fatal(err)
	}
	if !<-all {
		t.Fatal("all again was not passed on")
	}
	if ev := recordEvent(t, events, "record-step"); !strings.Contains(ev, `"n":2`) || !strings.Contains(ev, `"of":7`) || !strings.Contains(ev, "Alpha") {
		t.Fatalf("step event %s", ev)
	}
	if err := api.RecordSettings(false); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("a second recording: %v", err)
	}
	p, err := api.ModSettings()
	if err != nil || p.Record == nil || !p.Record.Busy || p.Record.Step == nil || p.Record.Step.N != 2 {
		t.Fatalf("the page during a recording: %+v %v", p.Record, err)
	}
	line := ""
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline) && !strings.Contains(line, "2 of 7"); time.Sleep(20 * time.Millisecond) {
		for _, r := range api.Tasks().Rows {
			if r.Kind == view.TaskRecord {
				line = r.Line
			}
		}
	}
	if !strings.Contains(line, "2 of 7  Alpha") {
		t.Fatalf("task line %q", line)
	}
	close(release)
	if ev := recordEvent(t, events, "record"); !strings.Contains(ev, `"ok":true`) || !strings.Contains(ev, "Settings windows recorded") {
		t.Fatalf("event %s", ev)
	}
	if p, err := api.ModSettings(); err != nil || p.Record.Busy {
		t.Fatalf("the page after it: %+v %v", p.Record, err)
	}
}

// TestRule16RecordStop: a recording stops on the player's word: its game ends, and the
// task and the event say stopped, not failed (16 §2.9).
func TestRule16RecordStop(t *testing.T) {
	t.Parallel()
	_, api, events := fixture(t)
	running := make(chan struct{})
	api.RecordChild = func(ctx context.Context, _, _, _ string, _ bool, step func(app.RecordStep)) error {
		close(running)
		<-ctx.Done()
		return errors.New("exit status 1") // the child killed with its game
	}
	if err := api.RecordSettingsStop(); err != nil { // nothing running: nothing to do
		t.Fatal(err)
	}
	if err := api.RecordSettings(false); err != nil {
		t.Fatal(err)
	}
	<-running
	if err := api.RecordSettingsStop(); err != nil {
		t.Fatal(err)
	}
	if ev := recordEvent(t, events, "record"); !strings.Contains(ev, `"stopped":true`) || !strings.Contains(ev, "Recording stopped") {
		t.Fatalf("event %s", ev)
	}
	for _, r := range api.Tasks().Rows {
		if r.Kind == view.TaskRecord && r.State != app.TaskStopped {
			t.Fatalf("task state %s", r.State)
		}
	}
}

// TestRule16RecordFailureInWords: the status line gives a failed recording's reason as its
// task does, in the window's language and without the CLI's "error:" (16 §2.9; VM V1
// 2026-12-23: the task was in Chinese, the status line in English).
func TestRule16RecordFailureInWords(t *testing.T) {
	_, api, events := fixture(t)
	view.SetLang("zh")
	t.Cleanup(func() { view.SetLang("en") })
	why := fmt.Sprintf(app.RecordNone, "the game did not start", "Player.log")
	api.RecordChild = func(context.Context, string, string, string, bool, func(app.RecordStep)) error {
		return errors.New("error: " + why)
	}
	if err := api.RecordSettings(false); err != nil {
		t.Fatal(err)
	}
	ev := recordEvent(t, events, "record")
	if strings.Contains(ev, "error:") || strings.Contains(ev, "the game did not start") || !strings.Contains(ev, view.Humanize(nil, why)) {
		t.Fatalf("event %s", ev)
	}
}

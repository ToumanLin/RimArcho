//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// recordTick is how often a running recording's task moves its bar and its time.
const recordTick = 2 * time.Second

// RecordSettings records the settings windows without a current record, or all of them
// (16 §2.9), as the window's own task: a hidden `archo mod-settings record` child, which
// starts the game in a test run. A "record-step" event tells the page how far it is, a
// "record" event how it ended. Its stop, and closing the window, end the game with it; what
// was recorded until then stays.
func (s *API) RecordSettings(all bool) error {
	s.mu.Lock()
	if s.busy["record"] {
		s.mu.Unlock()
		return errors.New(view.T("The settings windows are being recorded already"))
	}
	s.busy["record"] = true
	home, env, exe := s.a.Home, s.a.EnvName, s.Exe
	var est app.RecordEstimate
	var last *app.RecordResult
	envID := ""
	if e, err := s.a.Env(); err == nil && e != nil {
		envID, last = e.ID, s.a.LastRecording(e.ID)
		est = s.a.EstimateRecording(e, 0)
	}
	ctx, cancel := context.WithCancel(context.Background())
	task := s.beginSelf(view.TaskRecord, "", func() error { cancel(); return nil })
	start := time.Now()
	at := app.RecordStep{Phase: app.RecordStart}
	s.recordTask, s.recordStep, s.recordAt = task, at, start
	run := s.RecordChild
	if run == nil {
		run = app.ChildRecord
	}
	s.mu.Unlock()
	expected, frac := est.Total, 0.0
	show := func() {
		frac = max(frac, view.RecordFrac(at, time.Since(start), est.Load, est.Total)) // never back after a restart
		s.tasks.Update(task, func(t *app.Task) {
			t.Phase = view.RecordTaskPhase(at, time.Since(start), expected)
			t.Frac = frac
		})
	}
	show()
	step, shown := make(chan app.RecordStep, 64), make(chan struct{})
	go func() {
		defer close(shown)
		tick := time.NewTicker(recordTick) // not scheduled: a running task's bar and time, ends with it
		defer tick.Stop()
		for {
			select {
			case st, ok := <-step:
				if !ok {
					return
				}
				at = st
				if st.Phase == app.RecordStart {
					expected = view.RecordTotal(st, time.Since(start), est.Load, est.Total)
				}
				s.mu.Lock()
				s.recordStep = st
				s.mu.Unlock()
				s.send("record-step", map[string]any{"step": st, "ms": time.Since(start).Milliseconds(), "expected": expected.Milliseconds()})
			case <-tick.C:
			}
			show()
		}
	}()
	go func() {
		err := run(ctx, exe, home, env, all, func(st app.RecordStep) { step <- st })
		close(step)
		<-shown // its last update before the end
		stopped := ctx.Err() != nil && err != nil
		cancel()
		s.mu.Lock()
		s.busy["record"] = false
		if s.recordTask == task {
			s.recordTask = ""
		}
		var now *app.RecordResult
		if !s.a.Uninstalled && envID != "" {
			now = s.a.LastRecording(envID)
		}
		s.mu.Unlock()
		if now != nil && last != nil && now.At.Equal(last.At) {
			now = nil // it kept no result
		}
		ev := map[string]any{"ok": err == nil}
		if now != nil {
			ev["partial"] = len(now.Skipped)+now.Left > 0
		}
		switch {
		case stopped:
			text := view.T("Recording stopped")
			s.tasks.Finish(task, app.TaskStopped, text)
			ev["stopped"], ev["text"] = true, text
		case err != nil:
			s.endSelf(task, err, "")
			ev["text"] = failedText(view.TaskRecord, "", view.Humanize(nil, err.Error()))
		default:
			text := view.RecordDoneText(now)
			s.endSelf(task, nil, text)
			ev["text"] = text
		}
		s.send("record", ev)
	}()
	return nil
}

// RecordSettingsStop stops the running recording (the page's Stop, as its task's).
func (s *API) RecordSettingsStop() error {
	s.mu.Lock()
	task := s.recordTask
	s.mu.Unlock()
	if task == "" {
		return nil
	}
	return s.tasks.Stop(task)
}

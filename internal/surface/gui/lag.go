//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// lagTick is how often a running analysis's task moves its bar and its time.
const lagTick = 2 * time.Second

// LagAnalyze starts the deep lag analysis of a save (19 §10) as the window's own task: a
// hidden `archo lag <save> --deep` child, which starts the game in a test run. The task
// shows its steps and its time against the estimate; a "lag-step" event tells the card each
// step as it begins, a "lag" event that the run ended. Closing the window stops it (its
// task's stop, and the child is tied to the window): the test run and its game end with it.
func (s *API) LagAnalyze(save string) error {
	if save == "" {
		return errors.New(view.T("Load a save in the game once, then analyse it here"))
	}
	s.mu.Lock()
	if s.busy["lag"] {
		s.mu.Unlock()
		return errors.New(view.T("An analysis is already running"))
	}
	s.busy["lag"] = true
	home, env, exe := s.a.Home, s.a.EnvName, s.Exe
	var est app.LagEstimate
	if e, err := s.a.Env(); err == nil && e != nil {
		est = s.a.EstimateLag(e.ID)
	}
	ctx, cancel := context.WithCancel(context.Background())
	task := s.beginSelf(view.TaskLag, save, func() error { cancel(); return nil })
	s.lagTask = task
	run := s.LagChild
	if run == nil {
		run = app.ChildLag
	}
	s.mu.Unlock()
	start := time.Now()
	step := make(chan app.LagStep, len(app.LagSteps))
	at := app.LagStart
	show := func() {
		n := slices.Index(app.LagSteps, at)
		s.tasks.Update(task, func(t *app.Task) {
			t.Step, t.Phase = n+1, view.LagTaskPhase(at, save, time.Since(start), est.Total)
			t.Frac = view.LagFrac(n, time.Since(start), est.Total)
		})
	}
	show()
	shown := make(chan struct{})
	go func() {
		defer close(shown)
		tick := time.NewTicker(lagTick) // not scheduled: a running task's bar and time, ends with it
		defer tick.Stop()
		for {
			select {
			case st, ok := <-step:
				if !ok {
					return
				}
				at = st
				s.send("lag-step", map[string]any{"step": string(st), "ms": time.Since(start).Milliseconds()})
			case <-tick.C:
			}
			show()
		}
	}()
	go func() {
		err := run(ctx, exe, home, env, save, func(st app.LagStep) { step <- st })
		close(step)
		<-shown                                   // its last update before the end
		stopped := ctx.Err() != nil && err != nil // the player's stop: the test run and its game ended
		cancel()
		s.mu.Lock()
		s.busy["lag"] = false
		if s.lagTask == task {
			s.lagTask = ""
		}
		s.mu.Unlock()
		ev := map[string]any{"ok": err == nil}
		switch {
		case stopped:
			s.tasks.Finish(task, app.TaskStopped, view.T("Analysis stopped"))
			ev["stopped"] = true
		default:
			s.endSelf(task, err, view.T("Analysis done"))
			if err != nil {
				ev["error"] = failedText(view.TaskLag, save, view.Humanize(nil, err.Error()))
			}
		}
		s.send("lag", ev)
	}()
	return nil
}

// LagStop stops the running lag analysis (its card's Stop, as its task's): the test run and
// the game it started end; nothing is kept of it. No analysis running: nothing to do.
func (s *API) LagStop() error {
	s.mu.Lock()
	task := s.lagTask
	s.mu.Unlock()
	if task == "" {
		return nil
	}
	return s.tasks.Stop(task)
}

// PerfReport is Diagnostics › Game performance (16 §2.4.1): the newest lag analysis in
// full. It builds on Diagnostics' own read (the rail card and the last save), so the two
// pages always tell the same analysis.
func (s *API) PerfReport() (*view.PerfReport, error) {
	n := s.Needs()
	s.mu.Lock() // an automatic check reads the same open list
	defer s.mu.Unlock()
	st, err := s.a.LoadoutSnapshot()
	if err != nil {
		return nil, err
	}
	lag, save := n.Lag, n.LagSave
	if save == "" { // kept from before a save came (back) into the folder
		lag, save = view.LagNewest(s.a, st, lag)
	}
	return view.PerfReportOf(s.a, st, lag, save), nil
}

//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// lagTick is how often a running analysis's task moves its bar and its time.
const lagTick = 2 * time.Second

// LagAnalyze starts a deep lag analysis of a save with the current Game Config and list: the
// one-run report of Diagnostics' own card (19 §10).
func (s *API) LagAnalyze(save string) error {
	if save == "" {
		return errors.New(view.T("Load a save in the game once, then analyse it here"))
	}
	s.mu.Lock()
	env := s.a.EnvName
	s.mu.Unlock()
	return s.PerfStart(app.PerfSpec{Kind: app.PerfSingle, A: app.PerfSideSpec{Env: env, Save: save}, Deep: true})
}

// PerfStart makes a performance report (19 §10.1) as the window's own task: a hidden
// `archo perf run` child, which starts the game in test runs, one after another. The task
// shows its run, its step and its time; a "perf-run" event tells the page the same, a
// "lag-step" event the card each step as it begins, a "lag" event that it ended. Closing the
// window stops it (its task's stop, and the child is tied to the window): the test run and its
// game end with it, and the finished runs are kept.
func (s *API) PerfStart(spec app.PerfSpec) error {
	s.mu.Lock()
	if s.busy["lag"] {
		s.mu.Unlock()
		return errors.New(view.T("An analysis is already running"))
	}
	est, runs, err := s.a.EstimatePerf(spec)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	s.busy["lag"] = true
	home, exe := s.a.Home, s.Exe
	ctx, cancel := context.WithCancel(context.Background())
	now := time.Now()
	sides := 1
	switch spec.Kind {
	case app.PerfCompare:
		sides = 2
	case app.PerfGrowth:
		sides = len(spec.Saves)
	}
	state := &view.PerfRunState{Spec: spec, Save: perfSaveName(spec), Began: now, RunBegan: now, Expect: est, Order: app.PerfOrder(sides, runs/sides), Step: app.LagStart}
	task := s.beginSelf(view.TaskLag, state.Name(), func() error { cancel(); return nil })
	s.lagTask, s.perfRun = task, state
	run := s.PerfChild
	if run == nil {
		run = app.ChildPerf
	}
	s.mu.Unlock()
	events, shown := make(chan app.PerfEvent, 16), make(chan string, 1)
	go func() { shown <- s.followPerf(task, state, events) }()
	go func() {
		err := run(ctx, exe, home, spec, func(e app.PerfEvent) { events <- e })
		close(events)
		id := <-shown // its last update before the end
		stopped := ctx.Err() != nil
		cancel()
		s.endPerf(task, state.Name(), id, stopped, err)
	}()
	return nil
}

// perfSaveName is the name of the save spec measures, the last of several.
func perfSaveName(spec app.PerfSpec) string {
	save := spec.A.Save
	if spec.Kind == app.PerfGrowth {
		save = spec.Saves[len(spec.Saves)-1]
	}
	name := filepath.Base(save)
	if filepath.Ext(name) != ".rws" {
		return name
	}
	_, name = app.SplitSaveName(name) // without RimSaves' folder
	return name
}

// followPerf takes a report's events into its state and shows them until they end; the
// report's id once it is kept.
func (s *API) followPerf(task string, state *view.PerfRunState, events <-chan app.PerfEvent) (id string) {
	show := func() {
		s.mu.Lock()
		now := time.Now()
		p, line := view.PerfProgressOf(state, now), view.PerfTaskLine(state, now)
		s.mu.Unlock()
		s.tasks.Update(task, func(t *app.Task) { t.Step, t.Phase, t.Frac = p.At+1, line, p.Frac })
		s.send("perf-run", p)
	}
	show()
	tick := time.NewTicker(lagTick) // not scheduled: a running task's bar and time, ends with it
	defer tick.Stop()
	for {
		select {
		case e, ok := <-events:
			if !ok {
				return id
			}
			if e.ID != "" {
				id = e.ID
			}
			s.mu.Lock()
			now := time.Now()
			switch e.State {
			case "start":
				state.Step, state.RunBegan = app.LagStart, now
			case "step":
				state.Step = e.Step
			default:
				state.Done = append(state.Done, e)
				state.Step, state.RunBegan = app.LagStart, now
			}
			step, ms := state.Step, now.Sub(state.RunBegan).Milliseconds()
			s.mu.Unlock()
			if e.State == "start" || e.State == "step" {
				s.send("lag-step", map[string]any{"step": string(step), "ms": ms})
			}
		case <-tick.C:
		}
		show()
	}
}

// endPerf ends the report's task and tells the page: id is the kept report's, also of a
// stopped one with finished runs.
func (s *API) endPerf(task, name, id string, stopped bool, err error) {
	s.mu.Lock()
	s.busy["lag"] = false
	if s.lagTask == task {
		s.lagTask, s.perfRun = "", nil
	}
	s.mu.Unlock()
	ev := map[string]any{"ok": err == nil && !stopped, "id": id}
	switch {
	case stopped:
		s.tasks.Finish(task, app.TaskStopped, view.T("Analysis stopped"))
		ev["stopped"] = true
	default:
		s.endSelf(task, err, view.T("Analysis done"))
		if err != nil {
			ev["error"] = failedText(view.TaskLag, name, view.Humanize(nil, err.Error()))
		}
	}
	s.send("lag", ev)
}

// LagStop stops the running report (its page's or card's Stop, as its task's): the test run
// and the game it started end; the finished runs are kept. None running: nothing to do.
func (s *API) LagStop() error {
	s.mu.Lock()
	task := s.lagTask
	s.mu.Unlock()
	if task == "" {
		return nil
	}
	return s.tasks.Stop(task)
}

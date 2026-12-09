//go:build windows || cgo

package gui

import (
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// LagAnalyze starts the deep lag analysis of a save (19 §10) as the window's own task: a
// hidden `archo lag <save> --deep` child, which starts the game in a test run. Can it run's
// card shows the result on its next refresh; a "lag" event says the run ended.
func (s *API) LagAnalyze(save string) error {
	if save == "" {
		return errors.New(view.T("load a save in the game once, then analyse it here"))
	}
	s.mu.Lock()
	if s.busy["lag"] {
		s.mu.Unlock()
		return errors.New(view.T("an analysis is already running"))
	}
	s.busy["lag"] = true
	home, env, exe := s.a.Home, s.a.EnvName, s.Exe
	task := s.beginSelf(view.TaskLag, save, nil)
	run := s.LagChild
	if run == nil {
		run = app.ChildLag
	}
	s.mu.Unlock()
	go func() {
		err := run(exe, home, env, save)
		s.mu.Lock()
		s.busy["lag"] = false
		s.mu.Unlock()
		s.endSelf(task, err, view.T("analysis done"))
		ev := map[string]any{"ok": err == nil}
		if err != nil {
			ev["error"] = failedText(view.TaskLag, save, err.Error())
		}
		s.send("lag", ev)
	}()
	return nil
}

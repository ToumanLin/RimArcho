//go:build windows || cgo

package gui

import (
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

type editTarget struct {
	env, envName, planName string
	plan                   int64
}

const editDuringLaunch = "RimArcho is preparing a launch. Try editing the list again after the launch finishes."

func (s *API) editTargetLocked() editTarget {
	a := s.a
	target := editTarget{envName: a.EnvName, planName: a.PlanName, plan: a.OpenPlan}
	if e, err := a.Env(); err == nil {
		target.env = e.ID
		if target.plan == 0 && target.planName == "" {
			target.plan = a.Store.CurrentPlanID(e.ID)
		}
	}
	return target
}

// showsTargetLocked reports whether the board the page last read is target's list. The
// target is resolved at the click, so a Game Config or plan switched since the page read
// the board (the CLI, another window; until the window picks a Game Config itself it
// follows the stored current one) would take the edit (VM review 2026-12-02). The window's
// own switches drop the board (planDone, queueEnvironment), and edits drop it too (after):
// without a board there is nothing to compare, and the edit goes to the target as before.
func (s *API) showsTargetLocked(target editTarget) bool {
	if s.board == nil || s.board.St == nil || s.board.St.Plan == nil || s.board.St.Ix == nil || s.board.St.Ix.Env == nil {
		return true
	}
	if s.board.St.Ix.Env.ID != target.env {
		return false
	}
	return target.plan == 0 || s.board.St.Plan.ID == target.plan
}

// lockEdit waits for the OS lock before taking API.mu for the edit. The main
// App's implicit sync may try the OS lock once while holding API.mu. A single
// attempt there lets a waiting editor take API.mu without a lock cycle.
func (s *API) lockEdit() (func(), error) {
	s.mu.Lock()
	home, target := s.a.Home, s.editTargetLocked()
	s.mu.Unlock()
	guard, err := app.LockWorkspace(home, func() error {
		if s.launching.Load() {
			return errors.New(view.T(editDuringLaunch))
		}
		return nil
	})
	if err != nil {
		return nil, view.BusyError(err)
	}
	s.mu.Lock()
	closed := s.actionsClosed
	if closed || target != s.editTargetLocked() || !s.showsTargetLocked(target) {
		// The page reads the board again before the next edit.
		s.board = nil
		guard.Release()
		s.mu.Unlock()
		if closed {
			return nil, errors.New(view.T("Window is closing"))
		}
		return nil, errors.New(view.T("The open list or game config changed. Review the list and try again."))
	}
	release := guard.Bind(s.a)
	s.editFrom = s.editStartLocked()
	return func() {
		release()
		s.mu.Unlock()
	}, nil
}

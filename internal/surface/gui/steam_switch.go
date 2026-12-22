//go:build windows || cgo

package gui

import (
	"context"
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

type steamSwitchRun func(*app.App, context.Context, []string, []int64, bool, func(int, int, string)) (string, error)

func (s *API) StartSteamSwitch(refs []string, batches []int64, reuse bool) (string, error) {
	return s.startSteamSwitch(refs, batches, reuse, (*app.App).GUISteamSwitch)
}

func switchBusy() error { return errors.New(view.T("The last command is still running.")) }

func (s *API) startSteamSwitch(refs []string, batches []int64, reuse bool, run steamSwitchRun) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.needsClosed || s.creditClosed || s.creditID != "" || s.busy[view.TaskSteamSwitch] {
		return "", switchBusy()
	}
	if (len(refs) == 0) == (len(batches) == 0) {
		return "", view.ErrNothing
	}
	a, err := s.detachedSessionLocked()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancelCause(s.branchCtx)
	id := s.beginSelf(view.TaskSteamSwitch, "", func() error { cancel(context.Canceled); return nil })
	s.busy[view.TaskSteamSwitch] = true
	s.needsJobs.Add(1)
	go func() {
		defer s.needsJobs.Done()
		defer a.Close()
		defer cancel(nil)
		notified := false
		progress := func(done, total int, phase string) {
			if ctx.Err() != nil {
				return
			}
			s.tasks.Update(id, func(t *app.Task) { t.Done, t.Total, t.Phase = done, total, phase })
			// WaitSubscribeSeededWorkshop owns the 90-second readiness
			// deadline. Never interrupt a subscription that already started.
			if phase == "start-steam" && !notified {
				notified = true
				s.send("steam-switch-ready", map[string]any{})
			}
		}
		msg, err := run(a, ctx, refs, batches, reuse, progress)
		s.mu.Lock()
		delete(s.busy, view.TaskSteamSwitch)
		stopped := ctx.Err() != nil || s.tasks.StopAsked(id) || s.creditClosed
		if !stopped && err == nil && len(batches) > 0 {
			_, err = s.startCreditLocked()
		}
		s.mu.Unlock()
		if context.Cause(ctx) == context.DeadlineExceeded {
			err = context.DeadlineExceeded
		} else if stopped {
			s.tasks.Finish(id, app.TaskStopped, "")
			return
		}
		s.endSelf(id, err, msg)
	}()
	return id, nil
}

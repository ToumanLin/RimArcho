//go:build windows || cgo

package gui

import (
	"context"
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

type steamSwitchRun func(*app.App, context.Context, []string, func(int, int, string)) (string, error)

// StartSteamSwitch switches SteamCMD copies (refs) or a credit prompt's (batches) to Steam:
// with reuse through the queue, else now, from what Steam has cached.
func (s *API) StartSteamSwitch(refs []string, batches []int64, reuse bool) (string, error) {
	if reuse {
		return s.queueSteamSwitch(refs, batches)
	}
	return s.startSteamSwitch(refs, (*app.App).GUISteamSwitch)
}

func switchBusy() error { return errors.New(view.T("The last command is still running.")) }

func (s *API) startSteamSwitch(refs []string, run steamSwitchRun) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.needsClosed || s.creditClosed || s.creditID != "" || s.busy[view.TaskSteamSwitch] {
		return "", switchBusy()
	}
	if len(refs) == 0 {
		return "", view.ErrNothing
	}
	a, err := s.detachedSessionLocked()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(s.branchCtx)
	id := s.beginSelf(view.TaskSteamSwitch, "", func() error { cancel(); return nil })
	s.busy[view.TaskSteamSwitch] = true
	s.needsJobs.Add(1)
	go func() {
		defer s.needsJobs.Done()
		defer a.Close()
		defer cancel()
		progress := func(done, total int, phase string) {
			if ctx.Err() != nil {
				return
			}
			s.tasks.Update(id, func(t *app.Task) { t.Done, t.Total, t.Phase = done, total, phase })
		}
		msg, err := run(a, ctx, refs, progress)
		s.mu.Lock()
		delete(s.busy, view.TaskSteamSwitch)
		stopped := ctx.Err() != nil || s.tasks.StopAsked(id) || s.creditClosed
		if !s.creditClosed {
			_, _ = s.startCreditLocked() // copies the queue handed over meanwhile waited for this
		}
		s.mu.Unlock()
		if stopped {
			s.tasks.Finish(id, app.TaskStopped, "")
			return
		}
		s.endSelf(id, err, msg)
	}()
	return id, nil
}

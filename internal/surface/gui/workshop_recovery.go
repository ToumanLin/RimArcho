//go:build windows || cgo

package gui

import (
	"context"
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func (s *API) startRecovery(refs []string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.needsClosed || s.busy[view.TaskRecovery] {
		return "", errors.New(view.T("The last command is still running."))
	}
	if len(refs) != 1 || refs[0] == "" || refs[0] != s.a.WorkshopRecoverySource() {
		return "", view.ErrNothing
	}
	a, err := s.detachedSessionLocked()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(s.branchCtx)
	task := s.beginSelf(view.TaskRecovery, "", func() error { cancel(); return nil })
	s.busy[view.TaskRecovery] = true
	s.needsJobs.Add(1)
	go func(ref string) {
		defer s.needsJobs.Done()
		defer a.Close()
		defer cancel()
		ctx := app.WithRecoveryProgress(ctx, func(done, total int, id string) {
			s.tasks.Update(task, func(t *app.Task) { t.Done, t.Total, t.Phase = done, total, id })
		})
		s.filesMu.RLock()
		msg, err := a.RecoverWorkshop(ctx, ref, true, true)
		s.filesMu.RUnlock()
		s.mu.Lock()
		delete(s.busy, view.TaskRecovery)
		if err == nil {
			s.needsCache = nil
			s.needsSequence++
		}
		s.mu.Unlock()
		if err != nil && ctx.Err() != nil {
			s.tasks.Finish(task, app.TaskStopped, "")
			return
		}
		s.endSelf(task, err, msg)
	}(refs[0])
	return view.T("Background tasks") + " · " + view.TaskTitle(view.TaskRecovery), nil
}

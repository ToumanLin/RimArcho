//go:build windows || cgo

package gui

import (
	"context"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// One timer, started only after first paint. Detached sessions are closed after
// every pass so a sleeping scheduler retains neither inventory nor data indexes.
func (s *API) startAutomatic() {
	s.autoOnce.Do(func() {
		s.autoWG.Add(1)
		go func() {
			defer s.autoWG.Done()
			app.AutomaticLoop(s.branchCtx, s.automaticCycle)
		}()
	})
}

func (s *API) automaticCycle(parent context.Context) {
	// the first run decides on updates first (16 §2.15): the next minute's cycle tries again
	if parent.Err() != nil || s.guideHold.Load() {
		return
	}
	s.scheduleBeta()
	r, err := s.detachedReader()
	if err != nil {
		return
	}
	defer r.Close()
	ctx, cancel := context.WithTimeout(parent, 15*time.Minute)
	defer cancel()
	r.RunAutomaticCycle(ctx, func(kind string, run func() error) {
		if ctx.Err() != nil {
			return
		}
		// Yield to explicit work instead of checking metadata while files are replaced.
		for _, t := range s.tasks.List() {
			if !t.Ended() && !t.Idle() {
				return
			}
		}
		var release func()
		if kind == "session" || kind == "mods" {
			var e error
			release, e = s.beginAccount()
			if e != nil {
				return
			}
			defer release()
		}
		before := r.AutomaticStatus(kind)
		id := s.tasks.Begin(view.TaskAutomatic, view.AutomaticName(kind), nil)
		checkErr := run()
		after := r.AutomaticStatus(kind)
		state, result := app.TaskDone, view.AutomaticResult(after)
		if checkErr != nil {
			state = app.TaskFailed
		}
		// Automatic failures remain inspectable without red badges or failure notices.
		s.tasks.Update(id, func(t *app.Task) { t.Seen = true; t.Target = kind })
		s.tasks.Finish(id, state, result)
		s.mu.Lock()
		s.lib, s.board, s.needs = nil, nil, nil
		if kind == "data" {
			s.a.DropCommunityData()
		}
		s.mu.Unlock()
		if kind == "session" || kind == "mods" {
			s.ll = nil
		}
		s.subRevision.Add(1)
		if parent.Err() == nil && (kind != "self" || r.BetaUpdateMode() == "") {
			s.send("automatic-update", map[string]any{"kind": kind, "notice": view.AutomaticNotice(r, before, after)})
		}
	}) // the daily usage count (16 §2.14 "Usage count", §2.16.1 A17)
	if parent.Err() == nil {
		_, _ = r.SendUsagePing(ctx, "gui")
		_, _ = r.SendFacts(ctx, "gui")
		for _, t := range s.tasks.List() {
			if !t.Ended() && !t.Idle() {
				return
			}
		}
		r.SampleTransportResearch(app.WithStudyIdle(ctx, func() bool {
			for _, task := range s.tasks.List() {
				if !task.Ended() && !task.Idle() {
					return false
				}
			}
			return true
		}))
	}
}

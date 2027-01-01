//go:build windows || cgo

package gui

import (
	"context"
	"log"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Protected by API.mu. Generation changes invalidate a delayed download even
// if a player turns a choice off and back on before the first request returns.
type betaSchedule struct {
	mode       string
	generation uint64
	cancel     context.CancelFunc
	next       time.Time
	ready      *app.PreparedBeta
	closed     bool
}

func (s *API) scheduleBeta() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scheduleBetaLocked()
}

func (s *API) betaBusy() bool {
	for _, task := range s.tasks.List() {
		if !task.Ended() && !task.Idle() && task.Kind != view.TaskAutomatic {
			return true
		}
	}
	return false
}

func (s *API) scheduleBetaLocked() {
	b := &s.beta
	if b.closed || s.branchCtx == nil || s.branchCtx.Err() != nil || s.a.Uninstalled || s.guideHold.Load() {
		return
	}
	mode := s.a.BetaUpdateMode()
	if mode != b.mode {
		b.generation++
		if b.cancel != nil {
			b.cancel()
		}
		b.ready.Discard()
		b.ready, b.cancel, b.next, b.mode = nil, nil, time.Time{}, mode
	}
	if mode == "" || b.cancel != nil || time.Now().Before(b.next) || s.betaBusy() {
		return
	}
	r, err := s.detachedSessionLocked()
	if err != nil {
		return
	}
	b.generation++
	generation := b.generation
	ctx, cancel := context.WithTimeout(s.branchCtx, 20*time.Minute)
	b.cancel = cancel
	s.autoWG.Add(1)
	go func() {
		defer s.autoWG.Done()
		defer cancel()
		defer r.Close()
		work, begin := s.a.UpdateObserver(ctx)
		prepared, err := r.PrepareBetaUpdate(work, begin)
		s.mu.Lock()
		defer s.mu.Unlock()
		if b.closed || generation != b.generation {
			prepared.Discard()
			return
		}
		b.cancel = nil
		b.ready.Discard()
		b.ready = nil
		b.next = time.Now().Add(15 * time.Minute)
		if err != nil || ctx.Err() != nil || mode != s.a.BetaUpdateMode() {
			prepared.Discard()
			return
		}
		b.ready = prepared
		b.next = time.Now().Add(s.a.AutomaticInterval("self"))
	}()
}

// Called by native shutdown (including macOS) and by Run's defer. Never force
// a restart or wait for an incomplete download to finish on the close path.
func (s *API) finishBeta() {
	s.mu.Lock()
	b := &s.beta
	if b.closed {
		s.mu.Unlock()
		return
	}
	b.closed = true
	if b.cancel != nil {
		b.cancel()
	}
	p := b.ready
	b.ready = nil
	skip := p == nil || s.a.Uninstalled || s.betaBusy()
	s.mu.Unlock()
	u := s.UninstallStatus()
	if skip || u.Running || u.Done {
		p.Discard()
		return
	}
	if err := s.a.ApplyBetaOnExit(p); err != nil {
		log.Printf("Network Beta: update deferred on exit: %v", err)
	}
}

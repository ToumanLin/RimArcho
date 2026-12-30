//go:build windows || cgo

package gui

import (
	"context"
	"os"
	"sync"
	"testing"
)

// API.mu protects ready and cancel. Keep the latch even after a failure or
// a manual stop: only a new enable or a new window should try automatically.
type rscBootstrap struct {
	once   sync.Once
	ready  bool
	cancel context.CancelFunc
}

func (s *API) startRSC() {
	s.rsc.once.Do(func() {
		s.autoWG.Go(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.rsc.ready = true
			s.scheduleRSCLocked()
		})
	})
}

func (s *API) scheduleRSCLocked() {
	a := s.a
	if !s.rsc.ready || s.beta.closed || s.branchCtx == nil || testing.Testing() ||
		os.Getenv("RIMARCHO_MEMPROBE") != "" || a.Store == nil || a.SteamAPI != "" {
		return
	}
	enabled := !s.guideHold.Load() && !a.Uninstalled && rscAllowed(a)
	s.rsc.schedule(s.branchCtx, &s.autoWG, enabled, s.bootstrapRSC)
}

func (b *rscBootstrap) schedule(parent context.Context, wg *sync.WaitGroup, enabled bool, run func(context.Context)) {
	if !enabled && b.cancel != nil {
		b.cancel()
		b.cancel = nil
	}
	if !enabled || b.cancel != nil || parent.Err() != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	b.cancel = cancel
	wg.Go(func() {
		defer cancel()
		run(ctx)
	})
}

func (s *API) bootstrapRSC(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	a, err := s.detachedReader()
	if err != nil {
		return
	}
	defer a.Close()
	prepareRSC(ctx, a)
}

type rscReader interface {
	WorkshopFetch() bool
	ConnectorIssue() error
	PrepareConnector(context.Context) error
	PrewarmWorkshop(context.Context)
}

func rscAllowed(a rscReader) bool {
	return a.WorkshopFetch() && a.ConnectorIssue() == nil
}

// PrepareConnector joins any foreground download. Withdrawing consent
// cancels our wait, not another reader's transfer. Recheck before login.
func prepareRSC(ctx context.Context, a rscReader) {
	if ctx.Err() != nil || !rscAllowed(a) || a.PrepareConnector(ctx) != nil {
		return
	}
	if ctx.Err() == nil && rscAllowed(a) {
		a.PrewarmWorkshop(ctx)
	}
}

func (s *API) networkSettingLocked(key string) {
	switch key {
	case "network.research", "network.proxy", "workshop.engine", "workshop.fetch":
		s.scheduleRSCLocked()
	}
	switch key {
	case "network.beta", "network.research", "updates.auto":
		s.scheduleBetaLocked()
	}
}

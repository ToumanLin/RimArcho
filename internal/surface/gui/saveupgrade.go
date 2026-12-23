//go:build windows || cgo

package gui

import (
	"context"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The save upgrade (12 §1.7, 16 §2.16.1 A21): after an update whose save parser reads more,
// the saves the older parser read are read again while the window is idle, so Play review
// finds current reads instead of reading every save itself. The reads run in a background
// child process (app.ChildSavesUpgrade), which is ended as soon as the player's own work or
// a game starts; each save is stored as it is read, so the next pass, or the next start,
// goes on from there. Like database maintenance it is no task: nothing waits for it.

const (
	saveUpgradeFirst = 30 * time.Second // after the window is ready
	saveUpgradeRetry = time.Minute      // after a pass that was not idle or had to yield
	saveUpgradePace  = time.Second      // how often a running pass checks that it is still idle
)

// startSaveUpgrade starts the passes; they end for this window once one ran to its end or
// found nothing to upgrade, because a window never writes rows of an older parser.
func (s *API) startSaveUpgrade() {
	s.saveUpgradeOnce.Do(func() {
		s.autoWG.Add(1)
		go func() {
			defer s.autoWG.Done()
			saveUpgradePasses(s.branchCtx, s.saveUpgradeCycle)
		}()
	})
}

// saveUpgradePasses runs pass at the upgrade's times until it says it finished.
func saveUpgradePasses(ctx context.Context, pass func(context.Context) bool) {
	timer := time.NewTimer(saveUpgradeFirst)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if pass(ctx) {
				return
			}
			timer.Reset(saveUpgradeRetry)
		}
	}
}

// saveUpgradeCycle is one pass; false: not idle, or it had to yield, so another is due.
// A save that cannot be read is stored as failed by the pass and does not call for another
// one; one that another program holds is tried again at the next start.
func (s *API) saveUpgradeCycle(parent context.Context) (finished bool) {
	if !s.idlePass.TryLock() {
		return false
	}
	defer s.idlePass.Unlock()
	r, ok := s.saveUpgradeIdle()
	if !ok || parent.Err() != nil {
		return false
	}
	db, err := store.OpenSession(r.Store.Path)
	if err != nil {
		return false
	}
	r.Store = db
	saves, err := r.OutdatedSaves()
	envs, envErr := db.Envs()
	db.Close()
	if err != nil || envErr != nil {
		return false
	}
	if len(saves) == 0 {
		return true
	}
	noGame := func() bool { return r.MaintenanceGamesIdle(envs) }
	if !noGame() {
		return false
	}
	ctx, stop := whileIdle(parent, saveUpgradePace, func() bool {
		_, idle := s.saveUpgradeIdle()
		return idle && noGame()
	}, nil)
	defer stop()
	run := s.saves.upgrader
	if run == nil {
		run = func(ctx context.Context) error { return app.ChildSavesUpgrade(ctx, s.Exe, r.Home) }
	}
	_ = run(ctx)
	return ctx.Err() == nil
}

// saveUpgradeIdle is maintenanceSnapshot that also sees the Saves pages at work: a listing,
// a selected save's read or a Play review, which are no tasks.
func (s *API) saveUpgradeIdle() (*app.App, bool) {
	if !s.saves.read.mu.TryLock() {
		return nil, false
	}
	s.saves.read.mu.Unlock()
	s.saves.mu.Lock()
	busy := s.saves.closed || s.saves.stop != nil || s.saves.reading != ""
	s.saves.mu.Unlock()
	if busy {
		return nil, false
	}
	return s.maintenanceSnapshot()
}

//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// VersionTarget is the small, copy-specific part of a timeline used for a
// stale-view check. Never accept a remote latest manifest from the WebView.
type VersionTarget struct {
	Item, Env, Current, SourceID string
	Plan                         int64
	Steam                        bool
}

type workshopLatest struct {
	item, manifest string
	fetched        time.Time
}

// Incomplete pages may not have an on-disk index. Remember just the last
// server result; a miss falls back to the app's index or a conservative pause.
func (s *API) noteWorkshopLatest(page *WorkshopTimelinePage) {
	page.Latest = page.WorkshopHistoryPage.Current
	if page.Latest == "" || page.Stale {
		return
	}
	next := &workshopLatest{page.Item, page.Latest, page.Fetched}
	for {
		prev := s.workshopLatest.Load()
		if prev != nil && prev.item == page.Item && prev.fetched.After(next.fetched) {
			return
		}
		if s.workshopLatest.CompareAndSwap(prev, next) {
			return
		}
	}
}

func versionChanged() error {
	return errors.New(view.T("The copy or list changed. Reopen version history and try again."))
}

func versionSource(a *app.App, id, ref, manifest string, expected VersionTarget, replace bool) error {
	n, err := strconv.ParseUint(manifest, 10, 64)
	if err != nil || n == 0 || n == ^uint64(0) || strconv.FormatUint(n, 10) != manifest {
		return versionChanged()
	}
	st, err := a.Loadout()
	if err != nil {
		return err
	}
	var now WorkshopTimelinePage
	item := now.resolveCopies(a, st, id)
	if item == "" || item != expected.Item || now.Env != expected.Env || now.SourceID == "" ||
		now.SourceID != expected.SourceID || now.SourceRef != ref || now.Current != expected.Current ||
		now.Steam != expected.Steam || now.Plan != expected.Plan {
		return versionChanged()
	}
	if replace && (now.SourceID != id || now.Current == manifest && !now.CanPause || now.Steam && !now.InPlan) {
		return versionChanged()
	}
	return nil
}

// DownloadWorkshopVersion returns the resulting instance ID. Only an explicit
// replacement may change selection. A backup never switches even an empty list.
func (s *API) DownloadWorkshopVersion(id, ref, manifest string, expected VersionTarget, replace bool) (string, error) {
	a, done, err := s.actionSession(false)
	if err != nil {
		return "", err
	}
	defer done()
	if err := versionSource(a, id, ref, manifest, expected, replace); err != nil {
		return "", err
	}
	ctx := context.Background()
	var result *app.PinResult
	if replace {
		// The outer Current on WorkshopTimelinePage is the installed copy.
		// Only the server's own history read can identify an upstream latest.
		if latest := s.workshopLatest.Load(); latest != nil && latest.item == expected.Item &&
			!latest.fetched.After(a.Now()) && a.Now().Sub(latest.fetched) < 15*time.Minute {
			ctx = app.WithWorkshopLatest(ctx, latest.manifest)
		}
		result, err = a.ReplaceWorkshopVersion(ctx, ref, manifest)
	} else {
		result, err = a.SaveWorkshopVersion(ctx, ref, manifest, false)
	}
	s.mu.Lock()
	s.board = nil
	s.mu.Unlock()
	if err != nil {
		return "", err
	}
	if result == nil || result.CopyMod == nil {
		return "", versionChanged()
	}
	return result.CopyMod.ID, nil
}

func (s *API) ResumeWorkshopUpdates(id, ref string) error {
	a, done, err := s.actionSession(false)
	if err != nil {
		return err
	}
	defer done()
	ix, err := a.Index()
	if err != nil {
		return err
	}
	m, err := ix.ResolveOne(ref)
	if err != nil || m.ID != id || ix.Ref(id) != ref || !a.WorkshopUpdatesPaused(id) {
		return versionChanged()
	}
	if err := a.ResumeWorkshopUpdates(ref); err != nil {
		return err
	}
	s.mu.Lock()
	s.board = nil
	s.mu.Unlock()
	return nil
}

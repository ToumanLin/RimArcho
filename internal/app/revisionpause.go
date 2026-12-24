package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

const pausePrefix = "workshop:paused:"

// UpdatesPausedText is the version card's sentence, so a task says it in every language.
const UpdatesPausedText = "Automatic updates paused for this copy."

var errUpdatesPaused = errors.New(UpdatesPausedText)

// WorkshopUpdatesPaused takes an instance ID, never a Workshop item ID.
// A pause is a player choice, not a property inherited by future copies.
func (a *App) WorkshopUpdatesPaused(id string) bool {
	return id != "" && a.Store.Meta(pausePrefix+id) != ""
}

// CanPauseWorkshopUpdates: RimArcho updates the copy by itself, which it does only for
// SteamCMD copies.
func CanPauseWorkshopUpdates(m *store.Mod) bool {
	return m != nil && m.Kind == source.SteamCMD
}

// ResumeWorkshopUpdates does not download anything or change the global setting.
func (a *App) ResumeWorkshopUpdates(ref string) error {
	unlock, err := a.tryLaunch()
	if err != nil {
		return err
	}
	defer unlock()
	ix, err := a.Index()
	if err != nil {
		return err
	}
	m, err := ix.ResolveOne(ref)
	if err != nil {
		return err
	}
	ws, err := a.workshopVersionItem(ix, m)
	if err != nil || !m.Kind.Managed() || !historyID(ws) || !strings.HasPrefix(ref, "#") {
		return fmt.Errorf("expected a managed Workshop copy")
	}
	if err = a.Store.SetMeta(pausePrefix+m.ID, ""); err == nil {
		a.recordModUpdatesPending()
	}
	return err
}

type workshopLatestKey struct{}

// WithWorkshopLatest carries the upstream manifest confirmed by the timeline,
// not the selected copy's manifest or the active list's.
func WithWorkshopLatest(ctx context.Context, manifest string) context.Context {
	return context.WithValue(ctx, workshopLatestKey{}, manifest)
}

// Manifest IDs are opaque. Never sort them numerically or treat a missing
// history page as evidence that a pinned revision is the latest.
func (a *App) revisionPause(ctx context.Context, ws, manifest string) string {
	latest, _ := ctx.Value(workshopLatestKey{}).(string)
	if !historyID(latest) {
		if p, ok := a.historyCache(ws).read(); ok && !p.Stale {
			latest = p.Current
		}
	}
	if manifest == latest {
		return ""
	}
	return manifest
}

func (a *App) pausedSubscriptions(ss []Subscription) (map[string]string, error) {
	for _, s := range ss {
		if s.Mod.Kind == source.SteamCMD {
			return a.Store.MetaWithPrefix(pausePrefix)
		}
	}
	return nil, nil
}

func lockRevisionRoot(root string) func() {
	return accounts.Lock(filepath.Join(realOrAbs(root), ".archo-workshop-replace"))
}

// Explicit Sync of one copy is still allowed. Mass updates omit paused
// copies, including queues built from a previous subscription check.
func (u *subscriptionUpdate) excludePaused() error {
	if !u.batch {
		return nil
	}
	paused, err := u.a.pausedSubscriptions(u.ss)
	if err != nil {
		return err
	}
	n := 0
	for j, s := range u.ss {
		if paused[pausePrefix+s.Mod.ID] != "" {
			if !u.op.DryRun {
				u.done(j, errUpdatesPaused)
			}
			continue
		}
		u.ss[n], u.slots[n] = s, u.slots[j]
		n++
	}
	u.ss, u.slots = u.ss[:n], u.slots[:n]
	return nil
}

// A downgrade can complete between queue selection and acquiring this
// content root. Recheck before starting either download provider.
func (u *subscriptionUpdate) stillUpdating(g *steamCMDGroup) bool {
	for _, j := range g.indices {
		if u.a.WorkshopUpdatesPaused(u.ss[j].Mod.ID) {
			err := errUpdatesPaused
			for _, index := range g.indices {
				u.op.Items[index].Result = "failed: " + err.Error()
				u.done(index, err)
			}
			u.failures = append(u.failures, err)
			return false
		}
	}
	return true
}

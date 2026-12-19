package app

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// lockHandoff serializes the Steam decision and its journal checkpoint across
// foreground commands and background credit passes sharing this installation.
// A separate OS lock leaves SQLite and the launch lock free during Steam calls.
func (a *App) lockHandoff(ctx context.Context) (func(), error) {
	for {
		unlock, err := lockSourceLibraryFile(a.Store.Path+".handoff.lock", true)
		if err == nil || !sourceLockBusy(err) {
			return unlock, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// WorkshopHandoff asks Steam itself, never inferring account state from a
// manifest. The client decides whether cached files can actually be reused.
func (a *App) WorkshopHandoff(ctx context.Context, id string, apply bool) (string, error) {
	n, err := strconv.ParseUint(id, 10, 64)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != id {
		return "", fmt.Errorf("expected a numeric Workshop ID")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	unlock, err := a.lockHandoff(ctx)
	if err != nil {
		return "", err
	}
	defer unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := a.checkNoGame(); err != nil {
		return "", err
	}
	ix, err := a.Index()
	if err != nil {
		return "", err
	}
	var item store.CreditItem
	for _, m := range ix.Mods {
		if m.Kind != source.SteamCMD || m.Status != identity.Live || m.WorkshopID() != id {
			continue
		}
		if item.InstanceID != "" || ix.ModIsLink(m) {
			return "", fmt.Errorf("expected one unlinked SteamCMD copy of %s", id)
		}
		item = store.CreditItem{WorkshopID: id, InstanceID: m.ID, Name: m.DisplayName()}
	}
	if item.InstanceID == "" {
		return "", fmt.Errorf("no live SteamCMD copy of %s", id)
	}
	if a.steamWorkshopBusy() {
		return "", fmt.Errorf("wait for the current Steam Workshop download to finish")
	}
	// Do not subscribe a second time when Steam still returns its earlier
	// state. Resume the exact accepted item, not an unrelated credit batch.
	pending, err := a.CreditPending()
	if err != nil {
		return "", err
	}
	for _, old := range pending {
		if old.WorkshopID != id || old.Terminal() {
			continue
		}
		if old.InstanceID != item.InstanceID {
			return "A Steam handoff is already in progress. No new subscription requested.", nil
		}
		if !apply {
			if old.State == "pending" || old.State == "confirming" {
				return creditConfirming, nil
			}
			return "A Steam handoff is already in progress. No new subscription requested.", nil
		}
		// An explicit resume may find a batch still pending after a refusal.
		// Check manual subscription immediately, without reissuing the request.
		if old.State == "pending" {
			old.State = "confirming"
		}
		return a.resumeHandoff(ctx, old)
	}
	rep, err := a.runSteamContext(ctx, steamworks.State, []string{id})
	if err != nil {
		return "", err
	}
	if len(rep.Items) != 1 || rep.Items[0].ID != n || rep.Items[0].Result != "" {
		return "", fmt.Errorf("Steam did not confirm item state")
	}
	state := rep.Items[0].State
	const cached = steamworks.ItemInstalled
	const ready = cached | steamworks.ItemSubscribed
	if state != cached && state != ready {
		return "", fmt.Errorf("Steam has no ready installation of %s (state %d); no subscription requested, local copy kept", id, state)
	}
	if !apply {
		if state == cached {
			return "Steam has a cached copy. Subscribing may still download files.", nil
		}
		return "Already subscribed and installed. No new subscription is needed.", nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if state == cached {
		item.Result = creditConfirming
	}
	item, err = a.Store.BeginHandoff(a.Now(), item, state == ready)
	if err != nil {
		return "", err
	}
	if state == cached {
		c := creditRun{a: a, ctx: ctx}
		if _, _, err := c.subscribe(&item, true); err != nil {
			return "", err
		}
	}
	return a.resumeHandoff(ctx, item)
}

func (a *App) resumeHandoff(ctx context.Context, item store.CreditItem) (string, error) {
	c := creditRun{a: a, ctx: ctx, replace: a.ReplaceCreditItem}
	if _, err := c.install(&item); err != nil {
		return "", err
	}
	if item.Terminal() {
		if err := a.Store.FinishCreditBatches(); err != nil {
			return "", err
		}
	}
	return item.Result, nil
}

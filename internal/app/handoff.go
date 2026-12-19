package app

import (
	"context"
	"fmt"
	"strconv"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// lockHandoff serializes the Steam decision and its journal checkpoint across
// foreground commands and background credit passes sharing this installation.
// The DB path is a mutex key, not a SQLite transaction held across Steam calls.
func (a *App) lockHandoff() func() { return accounts.Lock(a.Store.Path) }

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
	unlock := a.lockHandoff()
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
		if !apply || old.InstanceID != item.InstanceID || old.State == "pending" {
			return "A Steam handoff is already in progress. No new subscription requested.", nil
		}
		return a.resumeHandoff(ctx, old)
	}
	rep, err := a.runSteamContext(ctx, steamworks.State, []string{id})
	if err != nil {
		return "", err
	}
	if len(rep.Items) != 1 || rep.Items[0].ID != n {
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
		r, err := a.runSteamContext(ctx, steamworks.Subscribe, []string{id})
		if err != nil {
			return "", err
		}
		if len(r.Items) != 1 || r.Items[0].ID != n || r.Items[0].Result != "ok" || r.Items[0].State&steamworks.ItemSubscribed == 0 {
			return "", fmt.Errorf("subscription unconfirmed; check Steam before retrying. Local copy kept")
		}
	}
	item, err = a.Store.BeginHandoff(a.Now(), item)
	if err != nil {
		return "", err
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

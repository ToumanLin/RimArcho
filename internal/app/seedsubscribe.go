package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// SubscribeSeededWorkshop relies on the signed-in Steam client for ownership.
// One explicit batch, no silent retries and no destructive cleanup of the source.
func (a *App) SubscribeSeededWorkshop(ctx context.Context, ids []string, apply bool) (string, error) {
	return a.subscribeSeeded(ctx, ids, apply, false)
}

// WaitSubscribeSeededWorkshop lets the player confirm before opening Steam.
// Waiting only retries read-only state probes, never a subscription.
func (a *App) WaitSubscribeSeededWorkshop(ctx context.Context, ids []string) (string, error) {
	return a.subscribeSeeded(ctx, ids, true, true)
}

func (a *App) subscribeSeeded(ctx context.Context, ids []string, apply, wait bool) (string, error) {
	if len(ids) == 0 || len(ids) > 50 {
		return "", fmt.Errorf("choose 1 to 50 Workshop IDs")
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if _, err := revisionNumber(id); err != nil || seen[id] {
			return "", fmt.Errorf("invalid or repeated Workshop ID %q", id)
		}
		seen[id] = true
	}
	unlock, err := a.lockHandoff(ctx)
	if err != nil {
		return "", err
	}
	defer unlock()
	if err := a.checkNoGame(); err != nil {
		return "", err
	}
	states, err := a.seedReady(ctx, ids, wait)
	if err != nil {
		return "", err
	}
	var pending []string
	for _, id := range ids {
		it := states[id]
		if it.Result != "" {
			return "", fmt.Errorf("unknown Steam state for %s", id)
		}
		switch it.State {
		case steamworks.ItemInstalled:
			pending = append(pending, id)
		case steamworks.ItemInstalled | steamworks.ItemSubscribed:
		default:
			return "", fmt.Errorf("Steam has no ready cached installation for %s (state %d); no subscriptions requested", id, it.State)
		}
	}
	if len(pending) == 0 {
		return "All items already subscribed and installed.", nil
	}
	if !apply {
		return "Subscribe in Steam: " + strings.Join(pending, ", ") + ". Steam may still download files. Originals kept. Use --apply to confirm.", nil
	}
	if err := a.checkNoGame(); err != nil {
		return "", err
	}
	replies, err := a.seedCall(ctx, steamworks.Subscribe, pending)
	if err != nil {
		return "", fmt.Errorf("check Steam before retrying; subscriptions may have changed: %w", err)
	}
	final, err := a.seedCall(ctx, steamworks.State, ids)
	if err != nil {
		return "", fmt.Errorf("check Steam for results: %w", err)
	}
	var lines []string
	ok := true
	for _, id := range ids {
		result := "already subscribed"
		if it, changed := replies[id]; changed {
			result = it.Result
			ok = ok && result == "ok"
		}
		ok = ok && final[id].State == steamworks.ItemInstalled|steamworks.ItemSubscribed && final[id].Result == ""
		lines = append(lines, fmt.Sprintf("%s: %s (Steam state %d)", id, result, final[id].State))
	}
	msg := strings.Join(lines, "; ") + ". Original copies kept."
	if !ok {
		return "", fmt.Errorf("check Steam for unfinished items: %s", msg)
	}
	return msg, nil
}

func (a *App) seedCall(ctx context.Context, op string, items []string) (map[string]steamworks.Item, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rep, err := a.runSteamContext(ctx, op, items)
	if err != nil {
		return nil, err
	}
	byID := map[string]steamworks.Item{}
	for _, it := range rep.Items {
		byID[strconv.FormatUint(it.ID, 10)] = it
	}
	if len(rep.Items) != len(items) {
		return nil, fmt.Errorf("incomplete Steam response; check subscriptions before retrying")
	}
	for _, id := range items {
		if _, ok := byID[id]; !ok {
			return nil, fmt.Errorf("missing Steam response for %s", id)
		}
	}
	return byID, nil

}
func (a *App) seedReady(ctx context.Context, ids []string, wait bool) (map[string]steamworks.Item, error) {
	if wait {
		var stop context.CancelFunc
		ctx, stop = context.WithTimeout(ctx, 90*time.Second)
		defer stop()
	}
	for {
		if a.steamRunning() {
			states, err := a.seedCall(ctx, steamworks.State, ids)
			var unavailable *SteamUnavailable
			if err == nil || !wait || !errors.As(err, &unavailable) || unavailable.incomplete {
				return states, err
			}
		} else if !wait {
			return nil, fmt.Errorf("start Steam and sign in first")
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("Steam not ready; no subscription requested: %w", ctx.Err())
		case <-time.After(500 * time.Millisecond):
		}
	}
}

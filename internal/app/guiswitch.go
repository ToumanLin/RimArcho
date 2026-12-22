package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// GUISteamSwitch switches copies Steam already has cached, one after another. File reuse
// goes through the queue (QueueSteamSwitch), credit answers through the credit worker.
func (a *App) GUISteamSwitch(ctx context.Context, refs []string, progress func(done, total int, phase string)) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(refs) == 0 {
		return "", fmt.Errorf("choose SteamCMD copies")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	items, err := a.switchItems(refs, nil)
	if err != nil {
		return "", err
	}
	report := func(n int) error {
		if progress != nil {
			progress(n, len(items), "switch")
		}
		return ctx.Err()
	}
	if err := report(0); err != nil {
		return "", err
	}
	var results []string
	for i, it := range items {
		msg, err := a.WorkshopHandoff(ctx, it.WorkshopID, true)
		if err != nil {
			return strings.Join(results, "\n"), err
		}
		results = append(results, msg)
		if err := report(i + 1); err != nil && i+1 < len(items) {
			return strings.Join(results, "\n"), err
		}
	}
	return strings.Join(results, "\n"), nil
}

func (a *App) switchItems(refs []string, batches []int64) ([]store.CreditItem, error) {
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	live := map[string]*store.Mod{}
	for _, m := range ix.Mods {
		if m.Kind != source.SteamCMD || m.Status != identity.Live {
			continue
		}
		id := m.WorkshopID()
		if _, exists := live[id]; exists {
			live[id] = nil
		} else {
			live[id] = m
		}
	}
	var items []store.CreditItem
	seen := map[string]bool{}
	add := func(m *store.Mod) error {
		if m == nil || live[m.WorkshopID()] != m || ix.ModIsLink(m) {
			return fmt.Errorf("choose a unique live SteamCMD copy")
		}
		id := m.WorkshopID()
		if _, err := revisionNumber(id); err != nil {
			return fmt.Errorf("invalid Workshop ID %q", id)
		}
		if seen[id] {
			if len(batches) > 0 {
				return nil
			}
			return fmt.Errorf("duplicate Workshop ID %s", id)
		}
		seen[id] = true
		items = append(items, store.CreditItem{InstanceID: m.ID, WorkshopID: id, Name: m.DisplayName()})
		return nil
	}
	for _, ref := range refs {
		m := ix.ByID[ref]
		if strings.HasPrefix(ref, "#") {
			m, err = ix.ResolveOne(ref)
			if err != nil {
				return nil, err
			}
		} else if m == nil {
			m = live[ref]
		}
		if err := add(m); err != nil {
			return nil, err
		}
	}
	if len(batches) > 0 {
		bs, err := a.Store.CreditBatches("prompt")
		if err != nil {
			return nil, err
		}
		due := map[int64]bool{}
		for _, b := range bs {
			due[b.ID] = true
		}
		for _, id := range batches {
			if !due[id] {
				return nil, fmt.Errorf("credit batch %d is no longer awaiting an answer", id)
			}
			delete(due, id)
			rows, err := a.Store.CreditItems(id)
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				m := ix.ByID[row.InstanceID]
				if m == nil || m.WorkshopID() != row.WorkshopID {
					return nil, fmt.Errorf("credit batch %d changed", id)
				}
				if err := add(m); err != nil {
					return nil, err
				}
			}
		}
	}
	if len(items) == 0 || len(items) > 50 {
		return nil, fmt.Errorf("choose 1 to 50 Workshop IDs")
	}
	return items, nil
}

// A pending handoff may already have sent Subscribe, even when Steam
// still reports cached-only files. Only ordinary handoff can resume it.
func (a *App) checkSwitchPending(ids []string) error {
	pending, err := a.CreditPending()
	if err != nil {
		return err
	}
	for _, it := range pending {
		if !it.Terminal() && slices.Contains(ids, it.WorkshopID) {
			return fmt.Errorf("a Steam handoff is already in progress for %s", it.WorkshopID)
		}
	}
	return nil
}

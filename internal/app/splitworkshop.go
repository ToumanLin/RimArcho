package app

import (
	"maps"
	"slices"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// splitOtherWorkshopItems moves inferred Lineage members with another Workshop ID than their
// Lineage's out into a Lineage of their own, one per Workshop ID (04 §2.1: two Workshop items
// are two Mods, even with one package id). Scans before 2026-12-10 joined them by package id;
// members the player confirmed or regrouped stay. Returns how many Instances moved.
func (a *App) splitOtherWorkshopItems(mods []*store.Mod) (int, error) {
	byLineage := map[string][]*store.Mod{}
	for _, m := range mods {
		byLineage[m.LineageID] = append(byLineage[m.LineageID], m)
	}
	moved := 0
	for _, members := range byLineage {
		groups := otherWorkshopGroups(members)
		for _, ws := range slices.Sorted(maps.Keys(groups)) {
			ids := groups[ws]
			if err := a.Store.SplitOtherWorkshopItem(ids, a.NewID(), a.Now()); err != nil {
				return moved, err
			}
			moved += len(ids)
		}
	}
	return moved, nil
}

// otherWorkshopGroups returns a Lineage's inferred members whose valid Workshop ID differs
// from the Lineage's own, by Workshop ID, each group led by its Workshop-like folder. The
// Lineage's Workshop ID is its founding members', else its earliest non-inferred one's.
func otherWorkshopGroups(members []*store.Mod) map[string][]string {
	if len(members) < 2 {
		return nil
	}
	own := ""
	for _, pass := range []func(*store.Mod) bool{
		func(m *store.Mod) bool { return m.LineageBasis == identity.BasisRoot },
		func(m *store.Mod) bool { return m.LineageBasis != identity.BasisInferred },
	} {
		var first *store.Mod
		for _, m := range members {
			if pass(m) && identity.ValidWorkshopID(m.WorkshopID()) && (first == nil || m.FirstSeen.Before(first.FirstSeen)) {
				first = m
			}
		}
		if first != nil {
			own = first.WorkshopID()
			break
		}
	}
	if own == "" {
		return nil
	}
	groups := map[string][]*store.Mod{}
	for _, m := range members {
		if ws := m.WorkshopID(); m.LineageBasis == identity.BasisInferred && identity.OtherWorkshopItem(own, ws) {
			groups[ws] = append(groups[ws], m)
		}
	}
	out := map[string][]string{}
	for ws, ms := range groups {
		slices.SortStableFunc(ms, func(x, y *store.Mod) int {
			if x.Kind.WorkshopLike() != y.Kind.WorkshopLike() {
				if x.Kind.WorkshopLike() {
					return -1
				}
				return 1
			}
			return x.FirstSeen.Compare(y.FirstSeen)
		})
		for _, m := range ms {
			out[ws] = append(out[ws], m.ID)
		}
	}
	return out
}

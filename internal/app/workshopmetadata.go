package app

import (
	"context"
	"slices"
	"time"
)

// WorkshopMetadata contains public item facts, not a subscription verdict.
// Children are Workshop references (collection members for collections);
// they are not evidence of a required RimWorld package or its load order.
type WorkshopMetadata struct {
	Title, AuthorID, Preview string
	Children                 []string
	Updated, Fetched         int64
	Stale                    bool
}

// WorkshopMetadata reads public facts for items such as missing dependencies.
// With fetch, only misses block; refresh also waits for cached items. Neither
// an offline read nor a failed refresh discards a previously known title.
func (a *App) WorkshopMetadata(ctx context.Context, ids []string, fetch, refresh bool) map[string]WorkshopMetadata {
	known, _ := a.cachedDetails(ctx, ids, fetch && a.WorkshopFetch(), refresh, false)
	out := make(map[string]WorkshopMetadata, len(known))
	for id, c := range known {
		if c.Result == 0 && c.Title != "" {
			// Legacy title-only results are display hints, never a positive
			// availability, ownership or subscription check.
			out[id] = WorkshopMetadata{Title: c.Title}
		} else if c.Result == 1 {
			out[id] = WorkshopMetadata{Title: c.Title, AuthorID: c.AuthorID, Preview: c.Preview, Children: slices.Clone(c.Children),
				Updated: c.TimeUpdated, Fetched: c.Fetched, Stale: a.Now().Sub(time.Unix(c.Fetched, 0)) >= offerFresh}
		}
	}
	return out
}

// cachedDetails is for display only. Update checks and subscription preflight
// must not classify a download from an old cache entry.
func (a *App) cachedDetails(ctx context.Context, ids []string, online, refresh, ranking bool) (map[string]workshopCache, bool) {
	var needsRanking bool
	now := a.Now()
	known := make(map[string]workshopCache)
	seen := make(map[string]bool)
	var ask, stale []string
	for _, id := range ids {
		if !isDigits(id) || seen[id] {
			continue
		}
		seen[id] = true
		c, ok := a.readWorkshopCache(id)
		if ok {
			known[id] = c
		}
		age := now.Sub(time.Unix(c.Fetched, 0))
		if ranking {
			// Including removed items. The window paints the cached order
			// first, then waits for the new order in its post-rest request.
			if !ok || age >= offerFresh || c.Result == 1 && c.Subs == 0 {
				needsRanking = true
				if online {
					ask = append(ask, id)
				}
			}
			continue
		}
		if !online {
			continue
		}
		switch {
		case !ok || refresh:
			ask = append(ask, id)
		case c.Result != 1:
			if age >= 24*time.Hour {
				ask = append(ask, id)
			}
		case c.Title == "":
			ask = append(ask, id)
		case age >= offerFresh:
			stale = append(stale, id)
		}
	}
	// A collection title may be stale when only the newly added items
	// are missing. Use spare room in that request, never an extra foreground
	// request just for stale titles. A fully cached view still returns at once.
	// The connector splits each web batch into smaller serial calls.
	if used := len(ask) % workshopBatchSize; used != 0 && len(stale) != 0 {
		n := min(workshopBatchSize-used, len(stale))
		ask = append(ask, stale[:n]...)
		stale = stale[n:]
	}
	if len(stale) != 0 {
		// Do not let overflow claim the shared connector before the miss.
		defer a.readDetails(ctx, stale, true)
	}
	if len(ask) == 0 {
		return known, needsRanking
	}
	var got map[string]workshopAnswer
	if ranking {
		got = a.workshopDetails(ctx, ask)
	} else {
		got = a.readDetails(ctx, ask, false)
	}
	for id, ans := range got {
		if cur, ok := known[id]; ok && ans.d.cacheable() && cur.supersedes(ans.d) {
			continue
		}
		if ans.d.cacheable() {
			known[id] = *ans.d
		} else if _, have := known[id]; !ranking && !have && ans.d != nil && ans.d.Result == 0 && ans.d.Title != "" {
			known[id] = workshopCache{Title: ans.d.Title}
		}
	}
	return known, needsRanking
}

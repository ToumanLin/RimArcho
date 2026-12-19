package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/source"
)

func (a *App) WorkshopHistory(ctx context.Context, ref string, offset uint32, refresh bool) (WorkshopHistoryPage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ids, err := workshopIDs([]string{strings.TrimPrefix(ref, "ws:")})
	if err != nil {
		return WorkshopHistoryPage{}, err
	}
	id := ids[0]
	return a.workshopHistory(ctx, id, offset, false, refresh)
}

// CachedWorkshopHistory is a network-free fast path for the GUI. When stale,
// the window can already display and search it while checking the first page.
func (a *App) CachedWorkshopHistory(id string, offset uint32) (WorkshopHistoryPage, bool) {
	p, ok := a.historyCache(id).read()
	if !ok {
		return WorkshopHistoryPage{}, false
	}
	page, err := historySlice(p, offset)
	return page, err == nil
}
func (a *App) historyCache(id string) historyCache {
	return historyCache{a.cacheDir("workshop-history"), id, a.Now().UTC(), writeFileAtomic}
}

func (a *App) workshopHistory(ctx context.Context, id string, offset uint32, full, refresh bool) (WorkshopHistoryPage, error) {
	ws, err := revisionNumber(id)
	if err != nil {
		return WorkshopHistoryPage{}, err
	}
	c := a.historyCache(id)
	if full && !refresh {
		if p, ok := c.read(); ok {
			return p, nil
		}
	}
	unlock := accounts.Lock(filepath.Join(c.base, id))
	defer unlock()
	if err := ctx.Err(); err != nil {
		return WorkshopHistoryPage{}, err
	}
	c.now = a.Now().UTC()
	old, ok := c.read()
	if ok && !refresh && (full || !old.Stale) {
		if full {
			return old, nil
		}
		return historySlice(old, offset)
	}
	if !a.WorkshopFetch() {
		if ok && !refresh {
			return historySlice(old, offset)
		}
		return WorkshopHistoryPage{}, fmt.Errorf("Workshop fetch disabled")
	}
	if !a.standaloneConnector(workshopAccount{account: "anonymous"}) {
		if ok && !refresh {
			return historySlice(old, offset)
		}
		return WorkshopHistoryPage{}, fmt.Errorf("select the Steam Connector first")
	}
	fetch := func(all bool, start uint32) (WorkshopHistoryPage, error) {
		if all {
			exe, err := a.playerConnector()
			if err != nil {
				return WorkshopHistoryPage{}, err
			}
			return readWorkshopIndex(ws, func(emit func(connectorEvent)) error {
				return connectorRequest(ctx, exe, filepath.Dir(exe), []string{id}, "history-index", 0, emit)
			})
		}
		return historyPage(ctx, c.base, id, start, refresh || ok, c.now, func(ctx context.Context, emit func(connectorEvent)) error {
			exe, err := a.playerConnector()
			if err != nil {
				return err
			}
			return connectorRequest(ctx, exe, filepath.Dir(exe), []string{id}, "history", 0, emit)
		})
	}
	if !ok && !full {
		page, err := fetch(false, offset)
		if err == nil && c.complete(page) && !page.Cached {
			return c.save(page)
		}
		return page, err
	}
	p, err := c.update(ctx, old, fetch)
	if err != nil {
		if ok && !refresh && ctx.Err() == nil {
			return historySlice(old, offset)
		}
		return WorkshopHistoryPage{}, err
	}
	if full {
		return p, nil
	}
	return historySlice(p, offset)
}

func (p WorkshopHistoryPage) valid(id string, offset uint32) bool {
	if _, err := revisionNumber(p.Current); err != nil || p.Item != id || p.Offset != offset || len(p.Rows) > historySize {
		return false
	}
	end := uint64(offset) + uint64(len(p.Rows))
	if end > uint64(p.Total) {
		return false
	}
	if end == uint64(p.Total) {
		return p.Next == 0
	}
	return len(p.Rows) > 0 && uint64(p.Next) == end
}

func historyPage(ctx context.Context, base, id string, offset uint32, refresh bool, now time.Time, run func(context.Context, func(connectorEvent)) error) (WorkshopHistoryPage, error) {
	var page WorkshopHistoryPage
	if err := ctx.Err(); err != nil {
		return page, err
	}
	if _, err := revisionNumber(id); err != nil {
		return page, err
	}
	folder := filepath.Join(base, id)
	path := filepath.Join(folder, fmt.Sprintf("%d.json", offset))
	safe := !source.IsLink(base) && !source.IsLink(folder) && !source.IsLink(path)
	if safe && !refresh {
		if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &page) == nil && page.valid(id, offset) && !page.Fetched.After(now) && now.Sub(page.Fetched) < 15*time.Minute {
			page.Cached = true
			return page, nil
		}
	}
	page = WorkshopHistoryPage{Item: id, Offset: offset, Fetched: now}
	done, bad := false, false
	err := run(context.WithValue(ctx, historyOffsetKey{}, offset), func(e connectorEvent) {
		if e.Stage == "login" {
			return
		}
		if done || strconv.FormatUint(e.ID, 10) != id {
			bad = true
			return
		}
		switch e.Stage {
		case "revision":
			var invalid bool
			page.Rows, _, invalid = appendRevision(page.Rows, e)
			bad = bad || invalid
		case "history":
			done = true
			page.Total = e.Total
			page.Current = strconv.FormatUint(e.Manifest, 10)
			end := uint64(offset) + uint64(len(page.Rows))
			if end < uint64(page.Total) {
				page.Next = uint32(end)
			}
		default:
			bad = true
		}
	})
	if err != nil {
		return WorkshopHistoryPage{}, err
	}
	if bad || !done || !page.valid(id, offset) {
		return WorkshopHistoryPage{}, fmt.Errorf("incomplete or out-of-range Workshop history page")
	}
	for i, row := range page.Rows {
		if row.Manifest == page.Current {
			page.Rows[i].Current = true
			break
		}
	}
	if safe && os.MkdirAll(folder, 0700) == nil {
		if b, err := json.Marshal(page); err == nil {
			_ = writeFileAtomic(path, b)
		}
	}
	return page, nil
}

// WorkshopSearchIndex reads all change notes in one session only on explicit request.
// No query or search text leaves the window. Never return a partial index as complete.
func (a *App) WorkshopSearchIndex(ctx context.Context, id string) (WorkshopHistoryPage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	return a.workshopHistory(ctx, id, 0, true, false)
}

func readWorkshopIndex(ws uint64, run func(func(connectorEvent)) error) (WorkshopHistoryPage, error) {
	page := WorkshopHistoryPage{Item: strconv.FormatUint(ws, 10)}
	done, bad := false, false
	err := run(func(e connectorEvent) {
		if e.Stage == "login" {
			return
		}
		if done || bad || e.ID != ws {
			bad = true
			return
		}
		switch e.Stage {
		case "revision":
			if len(page.Rows) >= maxIndexRows {
				bad = true
				return
			}
			rows, _, invalid := appendRevision(nil, e)
			if invalid || len(rows) != 1 {
				bad = true
				return
			}
			page.Rows = append(page.Rows, rows[0])
		case "history":
			done = true
			page.Total = e.Total
			page.Current = strconv.FormatUint(e.Manifest, 10)
			_, invalid := revisionNumber(page.Current)
			bad = invalid != nil || int(page.Total) != len(page.Rows)
		default:
			bad = true
		}
	})
	if err != nil || bad || !done {
		return WorkshopHistoryPage{}, fmt.Errorf("incomplete Workshop search index")
	}
	return page, nil
}

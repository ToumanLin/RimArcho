package app

import (
	"context"
	"encoding/json"
	"errors"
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

type HistoryRefresh struct {
	Item  string
	Total uint32
	Err   error
}

// RefreshWorkshopHistories builds missing indexes and refreshes existing ones.
// Hold one item lock at a time and release each full set of notes immediately.
func (a *App) RefreshWorkshopHistories(ctx context.Context, refs []string) ([]HistoryRefresh, error) {
	return historyBatch(ctx, refs, func(ctx context.Context, id string) (WorkshopHistoryPage, error) {
		return a.workshopHistory(ctx, id, 0, true, true)
	})
}

func historyBatch(ctx context.Context, refs []string, refresh func(context.Context, string) (WorkshopHistoryPage, error)) ([]HistoryRefresh, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	inputs := make([]string, len(refs))
	for i, ref := range refs {
		inputs[i] = strings.TrimPrefix(ref, "ws:")
	}
	ids, err := workshopIDs(inputs)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if !historyID(id) {
			return nil, fmt.Errorf("invalid Workshop ID %s", id)
		}
	}
	var results []HistoryRefresh
	var window *historyWindow
	for i, id := range ids {
		if i%4 == 0 {
			window = &historyWindow{ids: ids[i:min(len(ids), i+4)]}
		}
		ctx := context.WithValue(ctx, historySessionKey{}, window)
		window.ids = window.ids[1:]
		if err := ctx.Err(); err != nil {
			return results, err
		}
		page, err := refresh(ctx, id)
		// Retry a broken pipe once from a clean page, never a Steam rejection.
		if errors.Is(err, errSessionLost) && ctx.Err() == nil {
			page, err = refresh(ctx, id)
		}
		if err == nil && (!page.Indexed || page.Item != id) {
			err = fmt.Errorf("history index not saved")
		}
		results = append(results, HistoryRefresh{id, page.Total, err})
	}
	return results, ctx.Err()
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

// SavedWorkshopHistories is the Workshop items with a version history saved on this machine;
// the history itself may still turn out unreadable (CachedWorkshopHistory says).
func (a *App) SavedWorkshopHistories() map[string]bool {
	saved := map[string]bool{}
	dirs, _ := os.ReadDir(a.cacheDir("workshop-history")) // no folder: none saved
	for _, d := range dirs {
		if d.IsDir() {
			saved[d.Name()] = true
		}
	}
	return saved
}

func (a *App) historyCache(id string) historyCache {
	return historyCache{a.cacheDir("workshop-history"), id, a.Now().UTC(), writeFileAtomic}
}

func (a *App) workshopHistory(ctx context.Context, id string, offset uint32, full, refresh bool) (WorkshopHistoryPage, error) {
	ws, err := revisionNumber(id)
	if err != nil {
		return WorkshopHistoryPage{}, err
	}
	ctx, cancel := a.workshopSession().request(ctx)
	defer cancel()
	if err := ctx.Err(); err != nil {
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
	if issue := a.ConnectorIssue(); issue != nil {
		if ok && !refresh {
			return historySlice(old, offset)
		}
		return WorkshopHistoryPage{}, issue
	}
	fetch := func(all bool, start uint32) (WorkshopHistoryPage, error) {
		if all {
			return readWorkshopIndex(ws, func(emit func(connectorEvent)) error {
				return a.warmHistory(ctx, ws, 0, true, time.Time{}, emit)
			})
		}
		return historyPage(ctx, c.base, id, start, refresh || ok, c.now, func(ctx context.Context, emit func(connectorEvent)) error {
			return a.warmHistory(ctx, ws, start, false, old.Fetched, emit)
		})
	}
	if !ok && !full {
		page, err := fetch(false, offset)
		if err == nil && c.complete(page) && !page.Cached {
			return c.save(page)
		}
		return page, err
	}
	return c.refreshHistory(ctx, old, offset, full, refresh, fetch)
}

func (c historyCache) refreshHistory(ctx context.Context, old WorkshopHistoryPage, offset uint32, full, refresh bool, fetch historyFetch) (WorkshopHistoryPage, error) {
	p, err := c.update(ctx, old, fetch)
	// Never serve a new head over a saved tail from a different generation.
	// A first search with no saved index may still use its in-memory result.
	if err == nil && old.Indexed && !p.Indexed {
		err = fmt.Errorf("history index not saved")
	}
	if err != nil {
		if old.Indexed && !refresh && ctx.Err() == nil {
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
	if errors.Is(err, errSessionLost) || errors.Is(err, context.Canceled) {
		return WorkshopHistoryPage{}, err
	}
	if err != nil || bad || !done {
		return WorkshopHistoryPage{}, fmt.Errorf("incomplete Workshop search index")
	}
	return page, nil
}

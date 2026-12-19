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

	"github.com/ToumanLin/RimArcho/internal/source"
)

const historySize = 30

// Next is the Steam change offset, not a count of distinct manifests.
// A zero Next means the last page. Current is not an extra change row.
type WorkshopHistoryPage struct {
	Item, Current       string
	Offset, Next, Total uint32
	Rows                []WorkshopRevision
	Fetched             time.Time
	Cached              bool
}

func (a *App) WorkshopHistory(ctx context.Context, ref string, offset uint32, refresh bool) (WorkshopHistoryPage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ids, err := workshopIDs([]string{strings.TrimPrefix(ref, "ws:")})
	if err != nil {
		return WorkshopHistoryPage{}, err
	}
	id := ids[0]
	if !a.standaloneConnector(workshopAccount{account: "anonymous"}) {
		return WorkshopHistoryPage{}, fmt.Errorf("select the Steam Connector first")
	}
	return historyPage(ctx, a.cacheDir("workshop-history"), id, offset, refresh, a.Now().UTC(), func(ctx context.Context, emit func(connectorEvent)) error {
		exe, err := a.playerConnector()
		if err != nil {
			return err
		}
		return connectorRequest(ctx, exe, filepath.Dir(exe), ids, "history", 0, emit)
	})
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
	ws, err := revisionNumber(id)
	if err != nil {
		return WorkshopHistoryPage{}, err
	}
	exe, err := a.playerConnector()
	if err != nil {
		return WorkshopHistoryPage{}, err
	}
	return readWorkshopIndex(ws, func(emit func(connectorEvent)) error {
		return connectorRequest(ctx, exe, filepath.Dir(exe), []string{id}, "history-index", 0, emit)
	})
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
			if len(page.Rows) >= 3000 {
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

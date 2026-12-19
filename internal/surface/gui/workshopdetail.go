//go:build windows || cgo

package gui

import (
	"context"
	"fmt"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/view"
)

type WorkshopTimelinePage struct {
	app.WorkshopHistoryPage
	Active, ActiveRef string
	Installed         []string
}

func (s *API) WorkshopTimeline(id string, offset uint32, refresh bool) (WorkshopTimelinePage, error) {
	var out WorkshopTimelinePage
	r, err := s.detachedReader()
	if err != nil {
		return out, err
	}
	defer r.Close()
	st, err := r.Loadout()
	if err != nil {
		return out, err
	}
	ws, _ := r.WorkshopBase(st.Ix, id)
	if ws == "" {
		return out, fmt.Errorf("no Workshop item")
	}
	for _, other := range view.LineageIDs(st.Ix, id) {
		key, pin := r.WorkshopBase(st.Ix, other)
		if key != ws {
			continue
		}
		if pin != "" {
			out.Installed = append(out.Installed, pin)
		}
		if st.Plan != nil && st.List.Index(other) >= 0 {
			out.Active = pin
			out.ActiveRef = st.Ix.Ref(other)
		}
	}
	if !refresh {
		if cached, ok := r.CachedWorkshopHistory(ws, offset); ok {
			out.WorkshopHistoryPage = cached
			return out, nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	out.WorkshopHistoryPage, err = r.WorkshopHistory(ctx, ws, offset, refresh)
	return out, err
}
func (s *API) WorkshopDiff(ws, from, to string) (app.WorkshopDelta, error) {
	r, err := s.detachedReader()
	if err != nil {
		return app.WorkshopDelta{}, err
	}
	defer r.Close()
	return r.CompareWorkshop(context.Background(), ws, from, to)
}

type WorkshopEvent struct {
	At                    time.Time
	Label, Result, Detail string
	Shared                bool
}

func (s *API) WorkshopActivity(id string) ([]WorkshopEvent, error) {
	r, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	ix, err := r.Index()
	if err != nil {
		return nil, err
	}
	if ix.ByID[id] == nil {
		return nil, nil
	}
	items := map[string]bool{}
	for _, other := range view.LineageIDs(ix, id) {
		ws, _ := r.WorkshopBase(ix, other)
		if ws != "" {
			items[ws] = true
		}
	}
	rows, err := r.Operations(oplog.Query{Op: "workshop"})
	if err != nil {
		return nil, err
	}
	return copyEvents(rows, ix.Env.ID, id, items), nil
}

func copyEvents(rows []oplog.Row, env, id string, items map[string]bool) []WorkshopEvent {
	keys := map[string]bool{}
	for ws := range items {
		keys[app.WorkshopActivityTarget(ws, "")] = true
		keys[app.WorkshopActivityTarget(ws, id)] = false
	}
	var out []WorkshopEvent
	for _, row := range rows {
		shared, ok := keys[row.Target]
		if !ok || (row.EnvID != "" && row.EnvID != env) {
			continue
		}
		out = append(out, WorkshopEvent{At: row.At, Label: view.OpWhat(row.Op), Result: row.Result, Detail: row.Detail, Shared: shared})
	}
	return out
}

func (s *API) WorkshopSearchIndex(id string) (app.WorkshopHistoryPage, error) {
	r, err := s.detachedReader()
	if err != nil {
		return app.WorkshopHistoryPage{}, err
	}
	defer r.Close()
	ix, err := r.Index()
	if err != nil {
		return app.WorkshopHistoryPage{}, err
	}
	ws, _ := r.WorkshopBase(ix, id)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	return r.WorkshopSearchIndex(ctx, ws)
}

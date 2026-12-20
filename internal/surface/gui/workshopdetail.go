//go:build windows || cgo

package gui

import (
	"context"
	"fmt"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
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
	if !r.WorkshopFetch() {
		return out, fmt.Errorf("%s", view.T("Workshop fetch disabled"))
	}
	if issue := r.ConnectorIssue(); issue != nil {
		return out, fmt.Errorf("%s", view.T(issue.Error()))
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

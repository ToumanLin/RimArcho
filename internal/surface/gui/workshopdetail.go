//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/view"
)

type WorkshopTimelinePage struct {
	app.WorkshopHistoryPage
	CopyDir string
	// Shadow the history index's upstream Current on the wire. Rows retain
	// their own latest flag; an unknown local manifest stays empty.
	Current                  string
	CurrentRow               *app.WorkshopRevision
	CurrentOffset            uint32
	CurrentIndex             int
	Active, ActiveRef        string
	Installed                []string
	SourceID, SourceRef, Env string
	Plan                     int64
	Steam, InPlan            bool
	Latest                   string
	// CanPause: RimArcho updates this copy by itself (SteamCMD), so its installed version
	// can be chosen again to pause that, unless it is paused (h.pauses).
	CanPause bool
}

func (s *API) WorkshopTimeline(id string, offset uint32, refresh bool) (WorkshopTimelinePage, error) {
	out, err := s.workshopTimeline(id, offset, refresh, false)
	if err == nil {
		s.noteWorkshopLatest(&out)
	}
	if err == nil && offset == 0 {
		out.CurrentRow, out.CurrentOffset, out.CurrentIndex = out.OffPageRevision(out.Current)
	}
	return out, err
}

// The client merges the search index over the visible page. Both must
// describe the same selected instance, not the index's newest revision.
func (s *API) WorkshopSearchIndex(id string) (WorkshopTimelinePage, error) {
	out, err := s.workshopTimeline(id, 0, false, true)
	if err == nil {
		s.noteWorkshopLatest(&out)
	}
	return out, err
}

func (s *API) workshopTimeline(id string, offset uint32, refresh, full bool) (WorkshopTimelinePage, error) {
	var out WorkshopTimelinePage
	r, err := s.detachedReader()
	if err != nil {
		return out, err
	}
	defer r.Close()
	r.WorkspaceSnapshot() // a page read: a test run in another process does not block it
	st, err := r.Loadout()
	if err != nil {
		return out, err
	}
	out.CopyDir = r.LockDir()
	ws := out.resolveCopies(r, st, id)
	if ws == "" {
		return out, fmt.Errorf("no Workshop item")
	}
	if !full && !refresh {
		if cached, ok := r.CachedWorkshopHistory(ws, offset); ok {
			out.WorkshopHistoryPage = cached
			return out, nil
		}
	}
	if s.guideShown.Load() { // the usage guide shows only what is here (16 §2.19)
		return out, errors.New(view.T("Not saved locally"))
	}
	// RSC's own first download has no time limit; it shows among the background tasks.
	if r.WorkshopFetch() && r.ConnectorIssue() == nil {
		if err := r.PrepareConnector(s.branchCtx); err != nil {
			return out, errors.New(view.RSCError(err))
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if full {
		out.WorkshopHistoryPage, err = r.WorkshopSearchIndex(ctx, ws)
		return out, err
	}
	if !r.WorkshopFetch() {
		return out, fmt.Errorf("%s", view.T("Workshop fetch disabled"))
	}
	if issue := r.ConnectorIssue(); issue != nil {
		return out, fmt.Errorf("%s", view.T(issue.Error()))
	}
	out.WorkshopHistoryPage, err = r.WorkshopHistory(ctx, ws, offset, refresh)
	return out, err
}

// A local sibling can share one unambiguous release history, never another
// copy's installed manifest. Read each copy's evidence just once.
func (p *WorkshopTimelinePage) resolveCopies(r *app.App, st *app.LoadoutState, id string) string {
	ix := st.Ix
	m := ix.ByID[id]
	if m == nil || m.Status != identity.Live || m.Residue || ix.ModIsLink(m) {
		return ""
	}
	type evidence struct{ id, item, pin string }
	var copies []evidence
	var item, shared string
	mixed := false
	for _, other := range view.LineageIDs(ix, id) {
		key, pin := r.WorkshopBase(ix, other)
		if key == "" {
			continue
		}
		copies = append(copies, evidence{other, key, pin})
		if other == id {
			item, p.Current = key, pin
		}
		// A local PublishedFileId alone is not a source for its siblings.
		if ix.ByID[other].Kind.WorkshopLike() || pin != "" {
			mixed = mixed || shared != "" && shared != key
			shared = key
		}
	}
	if item == "" && !mixed {
		item = shared
	}
	p.Env = ix.Env.ID
	if st.Plan != nil {
		p.Plan = st.Plan.ID
		p.InPlan = st.List.Index(id) >= 0
	}
	p.Steam = m.Kind == source.Workshop
	p.CanPause = p.Current != "" && app.CanPauseWorkshopUpdates(m)
	// A managed local folder with one shared origin can be replaced even
	// before its first manifest is recorded. Never target a Git checkout or
	// infer a lock-library backup's provenance from its siblings.
	if item != "" && m.Kind.Managed() && !(m.Kind == source.Extra && m.SourceLabel == app.SubscribedLabel) &&
		(!r.IsLockSource(ix.Source(m.SourceID)) || p.Current != "") {
		p.SourceID, p.SourceRef = id, ix.Ref(id)
	}
	for _, c := range copies {
		if c.item != item {
			continue
		}
		// A non-Workshop sibling may download from its source, not replace it.
		if (p.SourceID == "" || c.id == id) && (ix.ByID[c.id].Kind.WorkshopLike() || c.pin != "") {
			p.SourceID, p.SourceRef = c.id, ix.Ref(c.id)
		}
		if c.pin != "" {
			p.Installed = append(p.Installed, c.pin)
		}
		if st.Plan != nil && st.List.Index(c.id) >= 0 {
			p.Active, p.ActiveRef = c.pin, ix.Ref(c.id)
		}
	}
	return item
}

func (s *API) WorkshopDiff(ws, from, to string) (app.WorkshopDelta, error) {
	r, err := s.detachedReader()
	if err != nil {
		return app.WorkshopDelta{}, err
	}
	defer r.Close()
	return r.CompareWorkshop(context.Background(), ws, from, to)
}

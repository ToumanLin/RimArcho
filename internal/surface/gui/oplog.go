//go:build windows || cgo

package gui

import (
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/view"
	"time"
)

// Operations is "What RimArcho did" under Background tasks (16 §2.16, 13 §1.3): the
// operation log, newest first. It reads only op_log, so it needs no page session.
func (s *API) Operations() (*view.OpsPage, error) {
	defer perftrace.Span("Operations")()
	return view.Operations(s.a)
}

// Workshop activity is a display-only view of the same operation log.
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

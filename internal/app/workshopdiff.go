package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// WorkshopBase returns only identity evidence, never an inferred version from a date.
func (a *App) WorkshopBase(ix *Index, id string) (ws, pin string) {
	m := ix.ByID[id]
	if m == nil || m.Status != identity.Live || m.Residue || ix.ModIsLink(m) {
		return "", ""
	}
	folder := ix.ModDir(m)
	ws = m.WorkshopID()
	var n uint64
	var err error
	switch {
	case a.IsLockSource(ix.Source(m.SourceID)):
		o, e := backupOrigin(folder)
		if e == nil && o.WorkshopID != "" {
			ws = o.WorkshopID
			n, err = revisionNumber(o.WorkshopManifest)
		}
	case m.Kind == source.Workshop:
		n, err = steamRecordedManifest(filepath.Dir(folder), ws, 0, false)
	case m.Kind == source.SteamCMD:
		n, err = localRevision(folder, ws)
	}
	if err == nil && n > 0 {
		pin = strconv.FormatUint(n, 10)
	}
	return ws, pin
}

type WorkshopDelta struct {
	Added, Modified, Removed int
	Bytes                    int64
	Files                    []string
}

// CompareWorkshop uses Steam metadata only, and never accepts filesystem paths.
func (a *App) CompareWorkshop(ctx context.Context, id, from, to string) (WorkshopDelta, error) {
	var d WorkshopDelta
	ws, err := revisionNumber(id)
	if err != nil {
		return d, err
	}
	base, err := revisionNumber(from)
	if err != nil {
		return d, err
	}
	target, err := revisionNumber(to)
	if err != nil {
		return d, err
	}
	exe, err := a.playerConnector()
	if err != nil {
		return d, err
	}
	return workshopComparison(ws, base, target, func(emit func(connectorEvent)) error {
		return connectorAction(ctx, exe, filepath.Dir(exe), []string{id}, "compare", target, from, emit)
	})
}

func workshopComparison(ws, base, target uint64, run func(func(connectorEvent)) error) (WorkshopDelta, error) {
	var d WorkshopDelta
	details, done, bad := false, false, false
	err := run(func(e connectorEvent) {
		if e.Stage == "login" {
			return
		}
		if e.ID != ws || done {
			bad = true
			return
		}
		switch e.Stage {
		case "details":
			bad = bad || details || e.Manifest != target
			details = true
		case "path":
			if !details || e.Name == "" || len(d.Files) >= 1000 {
				bad = true
				return
			}
			d.Files = append(d.Files, e.Name)
		case "compared":
			done = true
			bad = bad || e.Version != base || e.Manifest != target || e.Bytes < 0 || e.Added < 0 || e.Modified < 0 || e.Removed < 0 || len(d.Files) != min(1000, e.Added+e.Modified+e.Removed)
			d.Added, d.Modified, d.Removed, d.Bytes = e.Added, e.Modified, e.Removed, e.Bytes
		default:
			bad = true
		}
	})
	if err != nil || bad || !details || !done {
		return WorkshopDelta{}, fmt.Errorf("Workshop manifests unavailable for comparison")
	}
	return d, nil
}

func (a *App) logWorkshopAction(id, op, detail string, err error) {
	if a.Ops == nil {
		return
	}
	a.Ops.Add(oplog.Row{EnvID: a.opEnv(), Op: op, Target: "workshop:" + id, Detail: detail, Result: opResult(err, false)})
}

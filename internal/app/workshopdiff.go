package app

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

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
	case m.Kind.Managed() && !m.Kind.WorkshopLike() && !subscriptionSource(m):
		o, e := backupOrigin(folder)
		if e == nil && o.WorkshopID != "" && (a.IsLockSource(ix.Source(m.SourceID)) || historyID(o.WorkshopManifest)) {
			ws = o.WorkshopID
			n, err = revisionNumber(o.WorkshopManifest)
		}
	case m.Kind == source.Workshop:
		n, err = steamRecordedManifest(filepath.Dir(folder), ws, 0, false)
	case m.Kind == source.SteamCMD:
		n, err = localRevision(folder, ws)
	}
	if err == nil && n > 0 && n != ^uint64(0) {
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

// Capture the instance before verification or repair, not after a rescan.
// A Workshop ID alone never identifies the folder when copies coexist.
func (a *App) workshopCopyAt(target string) string {
	if a.Ops == nil || a.Store == nil {
		return ""
	}
	ix, err := a.Index()
	if err != nil {
		return ""
	}
	return ix.workshopCopyAt(target)
}

func (ix *Index) workshopCopyAt(target string) string {
	if target == "" {
		return ""
	}
	want := filepath.Clean(target)
	found := ""
	for _, m := range ix.Mods {
		if m.Status != identity.Live || m.Residue {
			continue
		}
		dir := filepath.Clean(ix.ModDir(m))
		if dir != want && !(runtime.GOOS == "windows" && strings.EqualFold(dir, want)) {
			continue
		}
		if found != "" {
			return ""
		}
		found = m.ID
	}
	return found
}

// WorkshopActivityTarget keeps the old item-only key for genuinely unassigned events.
func WorkshopActivityTarget(ws, instance string) string {
	key := "workshop:" + ws
	if instance != "" {
		key += ":copy:" + instance
	}
	return key
}

func (a *App) logWorkshopAction(id, instance, op, detail string, err error) {
	if a.Ops == nil {
		return
	}
	a.Ops.Add(oplog.Row{EnvID: a.opEnv(), Op: op, Target: WorkshopActivityTarget(id, instance), Detail: detail, Result: opResult(err, false)})
}

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// ReplaceWorkshopVersion is directed at one selected instance. A managed
// instance keeps its folder and every reference. Only the Steam client case
// needs a workspace edit, and that edit is confined to the current list.
func (a *App) ReplaceWorkshopVersion(ctx context.Context, ref, manifest string) (*PinResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	return a.replaceWorkshopVersion(ctx, ref, manifest, a.fetchWorkshopRevision)
}

type revisionTarget struct {
	before                        *LoadoutState
	mod                           *store.Mod
	dir, ws, old, manifest, pause string
	info                          os.FileInfo
	digest                        string
	installed                     bool // the version is there already: only its updates pause
}

func (a *App) revisionTarget(ctx context.Context, ref, manifest string) (*revisionTarget, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(ref, "#") {
		return nil, fmt.Errorf("select a Workshop copy by its #ref")
	}
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	m, err := st.Ix.ResolveOne(ref)
	if err != nil {
		return nil, err
	}
	if err = generatedRefusal(st.Ix, m, "replaced"); err != nil {
		return nil, err
	}
	ws, err := a.workshopVersionItem(st.Ix, m)
	if err != nil {
		return nil, err
	}
	if !historyID(ws) {
		return nil, fmt.Errorf("unknown Workshop item")
	}
	if m.Kind == source.Workshop && (st.Plan == nil || st.List.Index(m.ID) < 0) {
		return nil, fmt.Errorf("switch requires an enabled copy; use backup instead")
	}
	if err = a.checkNoGame(); err != nil {
		return nil, err
	}
	if manifest == "latest" {
		if _, err := a.playerConnector(); err != nil {
			return nil, err
		}
		d := a.connectorDetails(ctx, []string{ws})[ws].d
		if d == nil || !historyID(d.Manifest) {
			return nil, fmt.Errorf("latest Workshop manifest not confirmed")
		}
		manifest = d.Manifest
		ctx = WithWorkshopLatest(ctx, manifest)
	}
	if _, err = revisionNumber(manifest); err != nil {
		return nil, err
	}
	_, old := a.WorkshopBase(st.Ix, m.ID)
	t := &revisionTarget{before: st, mod: m, dir: st.Ix.ModDir(m), ws: ws, old: old, manifest: manifest, pause: a.revisionPause(ctx, ws, manifest), installed: old == manifest}
	if t.installed && (t.pause == "" || !CanPauseWorkshopUpdates(m) || a.WorkshopUpdatesPaused(m.ID)) {
		return nil, fmt.Errorf("this copy already has Workshop manifest %s", manifest)
	}
	if err = t.validate(st.Ix); err != nil {
		return nil, err
	}
	if t.installed {
		return t, nil
	}
	if m.Kind.Managed() {
		if _, err = a.PlanIncomingLinks(t.dir, t.dir); err != nil {
			return nil, err
		}
		_, t.digest, err = copyDigest(t.dir)
		if err != nil {
			return nil, err
		}
	}
	return t, nil
}

// Windows Lstat resolves a file ID lazily on the first SameFile call.
// Capture the ID from a handle now, before the directory can be renamed.
func revisionFolderInfo(dir string) (os.FileInfo, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Stat()
}

func (t *revisionTarget) validate(ix *Index) error {
	m := ix.ByID[t.mod.ID]
	if m == nil || m.SourceID != t.mod.SourceID || m.LineageID != t.mod.LineageID || m.SnapID != t.mod.SnapID || m.Kind != t.mod.Kind || ix.ModDir(m) != t.dir || ix.ModIsLink(m) {
		return fmt.Errorf("Workshop copy changed; refresh history")
	}
	s := ix.Source(m.SourceID)
	if s == nil || !samePath(filepath.Dir(t.dir), s.Root) || !samePath(filepath.Join(s.Root, m.Rel), t.dir) || source.IsLink(t.dir) || source.IsLink(filepath.Join(t.dir, ".rimarcho")) {
		return fmt.Errorf("unexpected Workshop folder")
	}
	fi, err := revisionFolderInfo(t.dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() || t.info != nil && !os.SameFile(fi, t.info) {
		return fmt.Errorf("Workshop copy changed; refresh history")
	}
	t.info = fi
	return nil
}

func (a *App) replaceWorkshopVersion(ctx context.Context, ref, manifest string, fetch revisionFetch) (res *PinResult, err error) {
	t, err := a.revisionTarget(ctx, ref, manifest)
	if err != nil {
		return nil, err
	}
	if t.installed {
		return a.keepRevision(ctx, t)
	}
	instance, detail := t.mod.ID, t.manifest
	if t.old != "" {
		detail = t.old + " -> " + t.manifest
	}
	defer func() { a.logWorkshopAction(t.ws, instance, oplog.WorkshopSwitch, detail, err) }()
	files, err := a.acquireRevision(ctx, t.before.Ix, t.mod, t.ws, t.manifest, fetch)
	if err != nil {
		return nil, err
	}
	defer files.close()
	detail += " (" + files.from + ")"
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	unlock := a.lockRevisionProvider(t.mod.Kind, t.dir)
	defer unlock()
	release, err := a.tryLaunch()
	if err != nil {
		return nil, err
	}
	defer release()
	if err = a.recheckRevision(ctx, t); err != nil {
		return nil, err
	}
	res = &PinResult{From: t.mod, Reason: "Workshop manifest " + t.manifest}
	if t.mod.Kind == source.Workshop {
		err = a.independentRevision(ctx, t, files, res)
		if res.CopyMod != nil {
			instance = res.CopyMod.ID
			detail += " from " + ref
		}
	} else {
		err = a.installRevision(ctx, t, files, res)
	}
	if err == nil {
		a.recordModUpdatesPending()
	}
	return res, err
}

// keepRevision chooses the version a copy already has, after its updates were resumed: they
// pause again; nothing is downloaded and no file changes.
func (a *App) keepRevision(ctx context.Context, t *revisionTarget) (*PinResult, error) {
	defer a.lockRevisionProvider(t.mod.Kind, t.dir)()
	release, err := a.tryLaunch()
	if err != nil {
		return nil, err
	}
	defer release()
	if err = a.recheckRevision(ctx, t); err != nil {
		return nil, err
	}
	if err = a.Store.SetMeta(pausePrefix+t.mod.ID, t.pause); err != nil {
		return nil, err
	}
	a.recordModUpdatesPending()
	return &PinResult{From: t.mod, CopyMod: t.mod, OnlyPaused: true, Reason: "Workshop manifest " + t.manifest}, nil
}

// Recovery and replacement take the same provider locks before the workspace.
func (a *App) lockRevisionProvider(kind source.Kind, dir string) func() {
	switch kind {
	case source.Workshop:
		return accounts.Lock(a.LockDir())
	case source.SteamCMD:
		unlockRoot := lockRevisionRoot(filepath.Dir(dir))
		tool, _ := a.findTool("steamcmd")
		unlock := accounts.Lock(a.workshopLockKey(tool))
		return func() { unlock(); unlockRoot() }
	default:
		return accounts.Lock(dir)
	}
}

func (a *App) recheckRevision(ctx context.Context, t *revisionTarget) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.checkNoGame(); err != nil {
		return err
	}
	now, err := a.Loadout()
	if err != nil {
		return err
	}
	if err = t.validate(now.Ix); err != nil {
		return err
	}
	m := now.Ix.ByID[t.mod.ID]
	item, err := a.workshopVersionItem(now.Ix, m)
	_, pin := a.WorkshopBase(now.Ix, m.ID)
	if err != nil || item != t.ws || pin != t.old || t.before.Ix.Env.ID != now.Ix.Env.ID {
		return fmt.Errorf("Workshop copy changed; refresh history")
	}
	if m.Kind == source.Workshop && (now.Plan == nil || now.Plan.ID != t.before.Plan.ID || now.List.Index(m.ID) < 0) {
		return fmt.Errorf("active plan changed; refresh history")
	}
	return nil
}

func (a *App) independentRevision(ctx context.Context, t *revisionTarget, files *revisionFiles, res *PinResult) error {
	name := "ws-" + t.ws + "-" + t.manifest
	if err := a.makeVersionLock(ctx, t.before, res, name, false, files.dir, t.ws, t.manifest); err != nil {
		return err
	}
	if res.CopyMod == nil {
		return fmt.Errorf("backup not indexed; plan unchanged")
	}
	if err := a.recheckRevision(ctx, t); err != nil {
		return err
	}
	res.Replaced = t.mod
	if err := a.Store.SetMeta(pausePrefix+res.CopyMod.ID, t.pause); err != nil {
		return err
	}
	if err := a.switchWorkshopCopy(ctx, t.before, res, t.ws, t.manifest); err != nil {
		return errors.Join(err, a.Store.SetMeta(pausePrefix+res.CopyMod.ID, ""))
	}
	return nil
}

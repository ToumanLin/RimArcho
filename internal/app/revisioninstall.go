package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// Stage on the target volume. Never import an uploader's subscription, Git
// configuration or origin; retain the selected copy's own private files.
func (a *App) prepareRevision(ctx context.Context, t *revisionTarget, files *revisionFiles, stage string, res *PinResult) error {
	res.Copy = &CopyResult{Dir: t.dir, onFile: func(int64) error { return ctx.Err() }}
	if err := copyTree(files.dir, files.dir, stage, "", res.Copy); err != nil {
		return err
	}
	_, digest, err := copyDigest(stage)
	if err != nil {
		return err
	}
	if digest != files.digest || len(res.Copy.Skipped) > 0 || source.AboutState(stage) != source.AboutPresent {
		return fmt.Errorf("Workshop snapshot changed during copy")
	}
	if d := scan.ReadDecl(stage, false); d.PackageID == "" || d.PackageID != t.mod.PackageID {
		return fmt.Errorf("Workshop snapshot does not match the selected mod")
	}
	for _, name := range []string{".rimarcho", ".git"} {
		src := filepath.Join(t.dir, name)
		fi, err := os.Lstat(src)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !fi.IsDir() || source.IsLink(src) {
			return fmt.Errorf("unexpected Workshop metadata folder")
		}
		meta := &CopyResult{keepAll: true, onFile: res.Copy.onFile}
		if err = copyTree(src, src, filepath.Join(stage, name), "", meta); err != nil {
			return err
		}
		if len(meta.Skipped) > 0 {
			return fmt.Errorf("unexpected link in Workshop metadata")
		}
	}
	if t.mod.Kind == source.SteamCMD {
		r, err := subscribe.Read(t.dir)
		if os.IsNotExist(err) {
			r = &subscribe.Record{Kind: "steamcmd", WorkshopID: t.ws}
		} else if err != nil {
			return err
		}
		if r.Kind != "steamcmd" || r.WorkshopID != t.ws {
			return fmt.Errorf("Workshop record mismatch")
		}
		r.Previous, r.PreviousAt = r.Installed, r.InstalledAt
		r.ConnectorManifest = t.manifest
		r.InstalledAt = a.Now().UTC()
		r.Installed = r.InstalledAt.Format(time.RFC3339)
		r.Latest, r.CheckError = "", ""
		return subscribe.Write(stage, r)
	}
	o, err := backupOrigin(t.dir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if o.InstanceID == "" {
		o.InstanceID = t.mod.ID
	}
	o.LineageID, o.WorkshopID, o.WorkshopManifest = t.mod.LineageID, t.ws, t.manifest
	o.SnapshotHash, o.CopiedAt, o.Textures = "", a.Now().UTC().Format(time.RFC3339), ""
	b, err := json.MarshalIndent(o, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Join(stage, ".rimarcho"), 0755); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(stage, scan.OriginFile), append(b, '\n'))
}

func (a *App) installRevision(ctx context.Context, t *revisionTarget, files *revisionFiles, res *PinResult) error {
	stage, err := os.MkdirTemp(filepath.Dir(t.dir), ".archo-revision-")
	if err != nil {
		return err
	}
	staged, err := revisionFolderInfo(stage)
	if err != nil {
		return err
	}
	// Once published, other processes may have written to this directory,
	// even through handles still open after rollback. Only discard private staging.
	published := false
	defer func() {
		if published {
			return
		}
		if fi, err := os.Lstat(stage); err == nil && os.SameFile(staged, fi) {
			os.RemoveAll(stage)
		}
	}()
	if err = a.prepareRevision(ctx, t, files, stage, res); err != nil {
		return err
	}
	if err = a.recheckRevision(ctx, t); err != nil {
		return err
	}
	old := stage + ".archo-old"
	paused := a.Store.Meta(pausePrefix + t.mod.ID)
	// Only explicit resume clears a pause.
	if paused != "" && t.pause == "" {
		t.pause = paused
	}
	return a.withIncomingLinks(t.dir, t.dir, func() error {
		_, digest, err := copyDigest(t.dir)
		if err != nil {
			return err
		}
		if digest != t.digest {
			return fmt.Errorf("Workshop files changed; refresh history")
		}
		if err = a.recheckRevision(ctx, t); err != nil {
			return err
		}
		if err = a.beginRevision(t, stage, files.digest, paused); err != nil {
			return err
		}
		if err = renameNoReplace(t.dir, old); err != nil {
			return errors.Join(err, a.Store.SetMeta(revisionJournalKey, ""))
		}
		if err = renameNoReplace(stage, t.dir); err != nil {
			if move := renameNoReplace(old, t.dir); move != nil {
				return errors.Join(err, move)
			}
			return errors.Join(err, a.Store.SetMeta(revisionJournalKey, ""))
		}
		published = true
		if err = a.commitRevision(ctx, t, res, old, files.digest); err == nil {
			// A failed cleanup is retried by the next scan; recycle committed.
			_ = a.Store.SetMeta(revisionJournalKey, "")
			return nil
		}
		// Never delete a preserved original when a third party has taken its
		// path. The scanner ignores .archo-* siblings, even after interruption.
		if fi, stat := os.Lstat(t.dir); stat != nil || !os.SameFile(staged, fi) {
			return errors.Join(err, fmt.Errorf("original retained at %s", old))
		}
		if move := renameNoReplace(t.dir, stage); move != nil {
			return errors.Join(err, fmt.Errorf("original retained at %s: %w", old, move))
		}
		err = errors.Join(err, fmt.Errorf("replacement retained at %s", stage))
		if move := renameNoReplace(old, t.dir); move != nil {
			return errors.Join(err, fmt.Errorf("original retained at %s: %w", old, move))
		}
		res.CopyMod = nil
		_, scanErr := a.scanRevision(t)
		if restore := a.Store.SetMeta(pausePrefix+t.mod.ID, paused); restore != nil {
			return errors.Join(err, scanErr, restore)
		}
		return errors.Join(err, scanErr, a.Store.SetMeta(revisionJournalKey, ""))
	})
}

func (a *App) scanRevision(t *revisionTarget) (*ScanReport, error) {
	delete(a.subscriptionCache, t.dir)
	e := t.before.Ix.Env
	if t.mod.Kind == source.Elsewhere {
		other, err := a.Store.EnvForGame(t.before.Ix.Source(t.mod.SourceID).EnvID)
		if err != nil || other == nil {
			return nil, fmt.Errorf("Workshop game configuration missing")
		}
		e = other
	}
	return a.scanEnvironment(e, ScanOptions{Sources: []string{t.mod.SourceID}, Full: true, deferLoadout: true})
}

func (a *App) commitRevision(ctx context.Context, t *revisionTarget, res *PinResult, old, expected string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.Store.SetMeta(pausePrefix+t.mod.ID, t.pause); err != nil {
		return err
	}
	var err error
	res.Scan, err = a.scanRevision(t)
	if err != nil {
		return err
	}
	ix, err := a.Index()
	if err != nil {
		return err
	}
	m := ix.ModAt(t.dir)
	ws, pin := a.WorkshopBase(ix, t.mod.ID)
	if m == nil || m.ID != t.mod.ID || m.LineageID != t.mod.LineageID || ws != t.ws || pin != t.manifest {
		return fmt.Errorf("Workshop copy identity changed; rolling back")
	}
	if _, digest, err := copyDigest(t.dir); err != nil || digest != expected {
		return fmt.Errorf("Workshop files changed; rolling back")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = a.recycleTarget(old); err != nil {
		return err
	}
	res.CopyMod = m
	return nil
}

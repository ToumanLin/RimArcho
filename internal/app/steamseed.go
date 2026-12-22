package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// SeedWorkshop prepares installed files only. Steam retains control of subscriptions.
func (a *App) SeedWorkshop(ctx context.Context, ids []string, apply bool) (string, error) {
	if len(ids) == 0 || len(ids) > 50 {
		return "", errors.New("choose 1 to 50 Workshop IDs")
	}
	dirs := map[string]string{}
	for _, id := range ids {
		if _, err := revisionNumber(id); err != nil {
			return "", fmt.Errorf("invalid Workshop ID %q", id)
		}
		if _, ok := dirs[id]; ok {
			return "", fmt.Errorf("duplicate Workshop ID %s", id)
		}
		dirs[id] = ""
	}
	unlock, err := a.lockHandoff(ctx)
	if err != nil {
		return "", err
	}
	defer unlock()
	ix, err := a.Index()
	if err != nil {
		return "", err
	}
	var ref string
	for _, s := range ix.Sources {
		if s.Kind == source.Workshop && s.Status == source.StatusOK {
			if ref != "" {
				return "", errors.New("expected one registered Workshop root")
			}
			ref = s.ID
		}
	}
	root, err := a.recoverySource(ref)
	if err != nil {
		return "", err
	}
	for _, m := range ix.Mods {
		id := m.WorkshopID()
		if _, ok := dirs[id]; !ok || !subscriptionSource(m) {
			continue
		}
		s := ix.Source(m.SourceID)
		dir := ix.ModDir(m)
		if s == nil || s.Kind != m.Kind || s.Status != source.StatusOK || !filepath.IsAbs(dir) || !samePath(filepath.Dir(dir), s.Root) || ix.ModIsLink(m) || dirs[id] != "" || source.Within(dir, root) || source.Within(root, dir) {
			return "", fmt.Errorf("expected one unlinked registered source for %s", id)
		}
		dirs[id] = dir
	}
	for _, id := range ids {
		if dirs[id] == "" {
			return "", fmt.Errorf("no scanned RSC or SteamCMD files for %s", id)
		}
	}
	path := scan.ACFPathFor(root)
	release := accounts.Lock(path)
	defer release()
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	guard, err := verificationGuard(ctx, root, func() error {
		if err := a.checkNoGame(); err != nil {
			return err
		}
		if !steamRecoveryOffline() {
			return errors.New("exit Steam completely before seeding Workshop files (Windows only)")
		}
		if source.IsLink(filepath.Dir(root)) {
			return errors.New("linked Workshop content root")
		}
		return recoveryGuard(path, raw)
	})
	if err != nil {
		return "", err
	}
	if err := guard(); err != nil {
		return "", err
	}
	exe, err := a.connectorExe(ctx)
	if err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(filepath.Dir(exe), ".archo-tmp-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	entries, err := seedRemote(ctx, exe, stage, ids)
	if err != nil {
		return "", err
	}
	ctx, closeSession := withVerifySession(ctx, len(ids))
	defer closeSession()
	return a.seedVerified(ctx, root, raw, ids, dirs, entries, apply, guard, func(dir, id string, pin uint64) (verifyReceipt, error) {
		return verifyPinned(ctx, exe, stage, dir, id, pin, true)
	})
}

// Inspect checks manifest files, not extras. Count all payload bytes and
// exclude the manager's private metadata from both the count and the copy.
// With dst it copies there and reports each path to made before creating it.
func seedTree(ctx context.Context, dir, dst string, made func(string)) (int64, int, error) {
	var size int64
	var files int
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if source.IsLink(p) {
			return fmt.Errorf("linked file: %s", p)
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil || rel == "." {
			return err
		}
		if d.IsDir() {
			if strings.EqualFold(rel, ".rimarcho") {
				return filepath.SkipDir
			}
			if dst != "" {
				if err := os.Mkdir(filepath.Join(dst, rel), 0755); err != nil {
					return err
				}
				made(filepath.Join(dst, rel))
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unexpected file: %s", p)
		}
		files++
		size += info.Size()
		if dst != "" {
			to := filepath.Join(dst, rel)
			if _, err := os.Lstat(to); !os.IsNotExist(err) {
				return fmt.Errorf("unexpected file: %s", to)
			}
			made(to)
			return copyNew(p, to)
		}
		return nil
	})
	return size, files, err
}

func (a *App) seedVerified(ctx context.Context, root string, raw []byte, ids []string, dirs map[string]string, entries workshopSnapshot, apply bool, guard func() error, verify func(string, string, uint64) (verifyReceipt, error)) (summary string, err error) {
	var checks []func() error
	inspect := func(dir, id string) error {
		item := entries[id]
		pin, err := revisionNumber(item.Manifest)
		if err != nil || item.TimeUpdated <= 0 {
			return fmt.Errorf("missing latest Workshop details for %s", id)
		}
		stamp, err := recoveryStamp(ctx, dir)
		if err != nil {
			return err
		}
		check, err := verificationGuard(ctx, dir, func() error {
			now, err := recoveryStamp(ctx, dir)
			if err != nil {
				return err
			}
			if now != stamp {
				return fmt.Errorf("files changed for %s", id)
			}
			return nil
		})
		if err != nil {
			return err
		}
		size, files, err := seedTree(ctx, dir, "", nil)
		if err != nil {
			return err
		}
		r, err := verify(dir, id, pin)
		if err != nil {
			return fmt.Errorf("verify %s: %w", id, err)
		}
		if size <= 0 || r.report.Manifest != pin || r.report.Damaged != 0 || r.report.Files != files || r.report.Bytes != size || item.Size != 0 && item.Size != size {
			return fmt.Errorf("files do not match latest manifest for %s", id)
		}
		item.Size = size
		entries[id] = item
		checks = append(checks, check)
		return nil
	}
	var total int64
	for _, id := range ids {
		if _, e := os.Lstat(filepath.Join(root, id)); !os.IsNotExist(e) {
			return "", fmt.Errorf("Workshop destination not available for %s", id)
		}
		if err := inspect(dirs[id], id); err != nil {
			return "", err
		}
		total += entries[id].Size
	}
	updated, err := scan.SeedInstalled(raw, entries)
	if err != nil {
		return "", err
	}
	validate := func() error {
		for _, check := range checks {
			if err := check(); err != nil {
				return err
			}
		}
		return guard()
	}
	if err := validate(); err != nil {
		return "", err
	}
	summary = fmt.Sprintf("%d Workshop items verified (%d bytes) in %s", len(ids), total, root)
	if !apply {
		return summary + "; preview only, use --apply to copy", nil
	}
	for _, id := range ids {
		if err := guard(); err != nil {
			return "", err
		}
		dst := filepath.Join(root, id)
		if err := os.Mkdir(dst, 0755); err != nil {
			return "", err
		}
		created, e := revisionFolderInfo(dst)
		if e != nil {
			return "", errors.Join(e, os.Remove(dst))
		}
		var stamp string
		var made []string
		defer func() {
			if err != nil {
				err = errors.Join(err, rollbackSeed(dst, root, created, stamp, made))
			}
		}()
		if _, _, err := seedTree(ctx, dirs[id], dst, func(p string) { made = append(made, p) }); err != nil {
			return "", err
		}
		stamp, err = recoveryStamp(ctx, dst)
		if err != nil {
			return "", err
		}
		if err := inspect(dst, id); err != nil {
			return "", err
		}
	}
	archive := a.workshopArchive(root)
	if err := os.MkdirAll(archive, 0700); err != nil {
		return "", err
	}
	backup := filepath.Join(archive, fmt.Sprintf("original-%x.acf", sha256.Sum256(raw)))
	if err := writeFileAtomic(backup, raw); err != nil {
		return "", err
	}
	if err := validate(); err != nil {
		return "", err
	}
	if err := writeFileAtomic(scan.ACFPathFor(root), updated); err != nil {
		return "", err
	}
	return summary + "; copied without subscribing. Original: " + backup, nil
}

func seedRemote(ctx context.Context, exe, stage string, ids []string) (workshopSnapshot, error) {
	entries := workshopSnapshot{}
	for batch := range slices.Chunk(ids, workshopBatchSize) {
		invalid := false
		err := connectorRequest(ctx, exe, stage, batch, "details", 0, func(e connectorEvent) {
			if e.Stage != "details" {
				return
			}
			id := strconv.FormatUint(e.ID, 10)
			if !slices.Contains(batch, id) || entries[id].Manifest != "" || e.Version <= 0 || e.Manifest == 0 {
				invalid = true
				return
			}
			entries[id] = scan.ACFItem{Installed: true, Manifest: strconv.FormatUint(e.Manifest, 10), TimeUpdated: int64(e.Version)}
		})
		if err != nil {
			return nil, err
		}
		if invalid {
			return nil, errors.New("invalid remote Workshop details")
		}
	}
	return entries, nil
}

// Only remove an unchanged copy we finished creating, or the paths a stopped
// copy made (stamp empty). Another process may have started writing into the
// same folder before the batch failed: its files stay.
func rollbackSeed(dst, root string, created os.FileInfo, stamp string, made []string) error {
	now, err := revisionFolderInfo(dst)
	if err != nil || !os.SameFile(created, now) || source.IsLink(dst) || source.IsLink(root) || source.IsLink(filepath.Dir(root)) {
		return fmt.Errorf("rollback skipped changed path %s", dst)
	}
	if stamp == "" {
		for _, p := range slices.Backward(append([]string{dst}, made...)) {
			// Remove, not RemoveAll: a folder with someone else's file stays.
			if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("incomplete copy left for review: %w", err)
			}
		}
		return nil
	}
	current, err := recoveryStamp(context.Background(), dst)
	if err != nil || current != stamp {
		return fmt.Errorf("changed copy left for review: %s", dst)
	}
	return os.RemoveAll(dst)
}

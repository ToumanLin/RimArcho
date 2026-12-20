package app

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/vdf"
)

// Unlike the scanner, a repair must not infer installation from Details
// or subscription from a legacy manifest containing only Installed entries.
func steamRepairPin(root, id string, pin uint64) (uint64, error) {
	return steamRecordedManifest(root, id, pin, true)
}
func steamRecordedManifest(root, id string, pin uint64, writing bool) (uint64, error) {
	raw, err := os.ReadFile(scan.ACFPathFor(root))
	if err != nil {
		return 0, err
	}
	doc, err := vdf.Parse(raw)
	if err != nil {
		return 0, err
	}
	app := doc.Get("AppWorkshop")
	details := app.Get("WorkshopItemDetails").Get(id)
	installed := app.Str("WorkshopItemsInstalled", id, "manifest")
	current, err := revisionNumber(installed)
	if app.Str("appid") != "294100" || err != nil || current == 0 || details == nil || pin != 0 && pin != current {
		return 0, fmt.Errorf("Steam installation or manifest not confirmed")
	}
	if !writing {
		return current, nil
	}
	for _, flag := range []string{"NeedsDownload", "NeedsUpdate"} {
		if value := app.Str(flag); value != "" && value != "0" {
			return 0, fmt.Errorf("Steam update pending")
		}
	}
	for _, key := range []string{"manifest", "latest_manifest"} {
		if value := details.Str(key); value != "" && value != installed {
			return 0, fmt.Errorf("Steam must update this subscription first")
		}
	}
	return current, nil
}

// RepairSteamWorkshop never changes subscriptions or installation records.
// The helper only writes to staging. Steam's recorded manifest, the CDN
// manifest and the currently installed subscription must agree.
func (a *App) RepairSteamWorkshop(ctx context.Context, id string) (*SubscribeOp, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	lib, err := ix.steamVerifyLibrary(id)
	if err != nil {
		return nil, err
	}
	root := filepath.Join(lib, "steamapps", "workshop", "content", "294100")
	target := filepath.Join(root, id)
	release := accounts.Lock(target)
	defer release()
	var pin uint64
	guard := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := a.checkNoGame(); err != nil {
			return err
		}
		if a.steamWorkshopBusy() {
			return fmt.Errorf("wait for Steam downloads to finish")
		}
		current, err := steamRepairPin(root, id, pin)
		if err != nil {
			return err
		}
		pin = current
		state, err := a.runSteamContext(ctx, steamworks.State, []string{id})
		if err != nil {
			return err
		}
		if len(state.Items) != 1 || strconv.FormatUint(state.Items[0].ID, 10) != id || state.Items[0].State != steamworks.ItemSubscribed|steamworks.ItemInstalled {
			return fmt.Errorf("Steam must finish installing this subscription first")
		}
		return nil
	}
	if err = guard(); err != nil {
		return nil, err
	}
	exe, err := a.connectorExe(ctx)
	if err != nil {
		return nil, err
	}
	return a.restorePinned(ctx, exe, id, target, pin, guard, func() error {
		if a.steamWorkshopBusy() {
			return fmt.Errorf("Steam started an update")
		}
		_, err := steamRepairPin(root, id, pin)
		return err
	})
}

func (a *App) restorePinned(ctx context.Context, exe, id, target string, pin uint64, guard, check func() error) (out *SubscribeOp, failure error) {
	instance := a.workshopCopyAt(target)
	defer func() { a.logWorkshopAction(id, instance, oplog.WorkshopRepair, strconv.FormatUint(pin, 10), failure) }()
	dir, err := os.MkdirTemp(filepath.Dir(exe), ".archo-tmp-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	check, err = verificationGuard(ctx, target, check)
	if err != nil {
		return nil, err
	}
	// Reuse the anonymous session for the read-only check after writing.
	ctx, closeBatch := withVerifySession(ctx, 2)
	defer closeBatch()
	verifyStage(ctx, "check")
	receipt, err := verifyPinned(ctx, exe, dir, target, id, pin, false)
	if err != nil {
		return nil, err
	}
	if err = check(); err != nil {
		return nil, err
	}
	report, changes := receipt.report, receipt.changes
	op := &SubscribeOp{Action: "verify Steam Workshop"}
	stats := &WorkshopCheck{Files: report.Files, Damaged: report.Damaged, MissingBytes: report.Bytes - report.Reused, Manifest: strconv.FormatUint(pin, 10)}
	if len(changes) == 0 {
		op.Items = []SubscribeItem{{WorkshopCheck: stats, Name: "Workshop " + id, Result: "matches installed manifest; no repair needed"}}
		return op, nil
	}
	if err = guard(); err != nil {
		return nil, err
	}
	err = func() error {
		unlock, err := a.lockLaunch()
		if err != nil {
			return err
		}
		defer unlock()
		if err = a.checkNoGame(); err != nil {
			return err
		}
		verifyStage(ctx, "restore")
		return applyGuardedSteamFiles(ctx, target, filepath.Join(dir, id), changes, check)
	}()
	if err != nil {
		return nil, err
	}
	// The staging tree contains only changed files. Recheck the whole
	// installed manifest, including files edited during the transfer.
	if err := confirmRepair(ctx, report, check, func() (verifyReceipt, error) {
		fresh, err := os.MkdirTemp(filepath.Dir(exe), ".archo-tmp-")
		if err != nil {
			return verifyReceipt{}, err
		}
		defer os.RemoveAll(fresh)
		verifyStage(ctx, "check")
		return verifyPinned(ctx, exe, fresh, target, id, pin, true)
	}); err != nil {
		return nil, fmt.Errorf("%d files restored before stopping: %w", len(changes), err)
	}
	op.Action = "repaired and verified Steam Workshop"
	op.Items = []SubscribeItem{{WorkshopCheck: stats, Name: "Workshop " + id, Result: fmt.Sprintf("%d files restored and checked against manifest %d; subscription unchanged", len(changes), pin)}}
	return op, nil
}

// A sibling temp file keeps replacement atomic per file, even when the cache
// and Steam are on different drives. Retrying rechecks any completed files.
func applySteamFiles(ctx context.Context, target, stage string, changes []connectorEvent) error {
	return applyGuardedSteamFiles(ctx, target, stage, changes, ctx.Err)
}

func applyGuardedSteamFiles(ctx context.Context, target, stage string, changes []connectorEvent, check func() error) error {
	if err := check(); err != nil {
		return err
	}
	for dir := filepath.Clean(target); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if source.IsLink(dir) {
			return fmt.Errorf("linked Workshop directory")
		}
	}
	if source.IsLink(stage) {
		return fmt.Errorf("linked Workshop directory")
	}
	dst, err := os.OpenRoot(target)
	if err != nil {
		return err
	}
	defer dst.Close()
	src, err := os.OpenRoot(stage)
	if err != nil {
		return err
	}
	defer src.Close()
	seen := map[string]bool{}
	for _, c := range changes {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := filepath.FromSlash(c.Name)
		key := strings.ToLower(name)
		if !filepath.IsLocal(name) || name != filepath.Clean(name) || name == "." || strings.Contains(name, ":") || seen[key] || c.Bytes < 0 ||
			strings.Contains("/"+filepath.ToSlash(key)+"/", "/.rimarcho/") {
			return fmt.Errorf("invalid repair path")
		}
		seen[key] = true
		if err := checkSteamOriginalContext(ctx, dst, name, c); err != nil {
			return err
		}
		if err := checkSteamContentContext(ctx, src, name, c); err != nil {
			return err
		}
	}
	for i, c := range changes {
		if err := restoreSteamFile(ctx, dst, src, filepath.FromSlash(c.Name), c, check); err != nil {
			return fmt.Errorf("%d files restored before stopping: %w", i, err)
		}
	}
	return nil
}

func checkSteamOriginal(root *os.Root, name string, c connectorEvent) error {
	return checkSteamOriginalContext(context.Background(), root, name, c)
}

func checkSteamOriginalContext(ctx context.Context, root *os.Root, name string, c connectorEvent) error {
	path := ""
	for _, part := range strings.Split(name, string(filepath.Separator)) {
		path = filepath.Join(path, part)
		if source.IsLink(filepath.Join(root.Name(), path)) {
			return fmt.Errorf("linked Workshop path %q", path)
		}
	}
	info, err := root.Lstat(name)
	if c.Kind == "missing" && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || c.Kind != "modified" || !info.Mode().IsRegular() {
		return fmt.Errorf("file changed or inaccessible: %q", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, repairReader{ctx, f}); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), c.Before) {
		return fmt.Errorf("local file changed during verification: %q", name)
	}
	return nil
}

func checkSteamContent(root *os.Root, name string, c connectorEvent) error {
	return checkSteamContentContext(context.Background(), root, name, c)
}

func checkSteamContentContext(ctx context.Context, root *os.Root, name string, c connectorEvent) error {
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha1.New() // Steam depot file checksum
	n, err := io.Copy(h, repairReader{ctx, f})
	if err != nil {
		return err
	}
	if n != c.Bytes || !(strings.EqualFold(hex.EncodeToString(h.Sum(nil)), c.Expected) || n == 0 && c.Expected == strings.Repeat("0", 40)) {
		return fmt.Errorf("Workshop checksum mismatch for %q", name)
	}
	return nil
}

func restoreSteamFile(ctx context.Context, dst, src *os.Root, name string, c connectorEvent, check func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := checkSteamOriginalContext(ctx, dst, name, c); err != nil {
		return err
	}
	parent := filepath.Dir(name)
	if err := dst.MkdirAll(parent, 0755); err != nil {
		return err
	}
	tmp := filepath.Join(parent, ".archo-tmp-"+rand.Text())
	f, err := src.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	w, err := dst.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer dst.Remove(tmp)
	_, err = io.Copy(w, &repairReader{ctx, f})
	if err == nil {
		err = w.Sync()
	}
	if err = errors.Join(err, w.Close()); err != nil {
		return err
	}
	if err = checkSteamContentContext(ctx, dst, tmp, c); err != nil {
		return err
	}
	if err = check(); err != nil {
		return err
	}
	if err = checkSteamOriginalContext(ctx, dst, name, c); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if c.Kind != "missing" {
		return replaceSteamFile(dst, tmp, name, c)
	}
	if err = dst.Link(tmp, name); err != nil {
		return err
	}
	return checkSteamContent(dst, name, c)
}

package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// Keep installation metadata, not Steam account information or the subscription list.
type workshopSnapshot map[string]scan.ACFItem

func (a *App) workshopArchive(root string) string {
	return filepath.Join(a.Home, "workshop-recovery", fmt.Sprintf("%x", sha256.Sum256([]byte(filepath.Clean(root)))))
}

func (a *App) rememberWorkshop(root string) {
	if a.Home == "" {
		return
	}
	acf := scan.ReadACF(root)
	if acf == nil || !acf.HasDetails || acf.AppID != "294100" || acf.Emptied || acf.NeedsUpdate || acf.NeedsDownload {
		return
	}
	snap := workshopSnapshot{}
	for id, it := range acf.Items {
		if !it.Subscribed {
			continue
		}
		if !it.Installed || it.TimeUpdated <= 0 || it.Size <= 0 {
			return
		}
		if _, err := revisionNumber(it.Manifest); err != nil {
			return
		}
		if _, err := revisionNumber(id); err != nil {
			return
		}
		snap[id] = *it
	}
	if len(snap) == 0 {
		return
	}
	dir := a.workshopArchive(root)
	path := filepath.Join(dir, "installed.json")
	release := accounts.Lock(path)
	defer release()
	var history []workshopSnapshot
	b, err := os.ReadFile(path)
	if err == nil {
		if json.Unmarshal(b, &history) != nil {
			return
		}
		if len(history) > 0 && maps.Equal(history[0], snap) {
			return
		}
	} else if !os.IsNotExist(err) {
		return
	}
	history = append([]workshopSnapshot{snap}, history[:min(4, len(history))]...)
	data, err := json.Marshal(history)
	if err == nil && os.MkdirAll(dir, 0700) == nil {
		_ = writeFileAtomic(path, data)
	}
}

func (a *App) recoverySource(ref string) (string, error) {
	e, err := a.Env()
	if err != nil {
		return "", err
	}
	srcs, err := a.Store.Sources(e.GameID)
	if err != nil {
		return "", err
	}
	var root string
	for _, s := range srcs {
		if s.Kind == source.Workshop && s.Status == source.StatusOK && (ref == s.ID || ref == s.Ref()) {
			if root != "" {
				return "", errors.New("ambiguous Workshop source")
			}
			root = filepath.Clean(s.Root)
		}
	}
	if !filepath.IsAbs(root) || filepath.Base(root) != "294100" || !strings.EqualFold(filepath.Base(filepath.Dir(root)), "content") || !strings.EqualFold(filepath.Base(filepath.Dir(filepath.Dir(root))), "workshop") {
		return "", errors.New("choose a registered Steam Workshop source for RimWorld")
	}
	return root, nil
}

func recoveryCandidates(root string, acf *scan.ACF, history []workshopSnapshot) (workshopSnapshot, error) {
	if acf == nil || !acf.Emptied || acf.NeedsDownload || acf.NeedsUpdate {
		return nil, errors.New("expected an empty Steam installation list without a pending download or update")
	}
	entries := workshopSnapshot{}
	for id, v := range acf.Items {
		if _, err := revisionNumber(id); err != nil {
			return nil, err
		}
		target := filepath.Join(root, id)
		if st, err := os.Lstat(target); os.IsNotExist(err) {
			continue
		} else if err != nil || !st.IsDir() {
			return nil, fmt.Errorf("cannot inspect Workshop folder %s", id)
		}
		if source.IsLink(target) || source.AboutState(target) != source.AboutPresent {
			return nil, fmt.Errorf("cannot confirm Workshop folder %s", id)
		}
		if _, err := revisionNumber(v.Manifest); err != nil || v.TimeUpdated <= 0 {
			return nil, fmt.Errorf("missing revision for %s", id)
		}
		if history == nil {
			entries[id] = *v
			continue
		}
		for _, snap := range history {
			if old, ok := snap[id]; ok && old.Manifest == v.Manifest && old.TimeUpdated == v.TimeUpdated && old.Size > 0 {
				entries[id] = old
				break
			}
		}
		if _, ok := entries[id]; !ok {
			return nil, fmt.Errorf("no matching backup for %s; preview with --rebuild", id)
		}
	}
	if len(entries) == 0 {
		return nil, errors.New("no subscribed Workshop folders to recover")
	}
	return entries, nil
}

func recoveryGuard(path string, raw []byte) error {
	for p := path; ; p = filepath.Dir(p) {
		if source.IsLink(p) {
			return errors.New("linked Workshop path")
		}
		if p == filepath.Dir(p) {
			break
		}
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(raw, b) {
		return errors.New("Steam manifest changed; preview recovery again")
	}
	return nil
}

type recoveryProgressKey struct{}

// WithRecoveryProgress attaches a per-item observer without changing verification.
func WithRecoveryProgress(ctx context.Context, report func(done, total int, id string)) context.Context {
	return context.WithValue(ctx, recoveryProgressKey{}, report)
}

// RecoverWorkshop never starts Steam or repairs files. Any uncertain item aborts the whole write.
func (a *App) RecoverWorkshop(ctx context.Context, ref string, rebuild, apply bool) (string, error) {
	root, err := a.recoverySource(ref)
	if err != nil {
		return "", err
	}
	path := scan.ACFPathFor(root)
	release := accounts.Lock(path)
	defer release()
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	acf, err := scan.ParseACF(path, raw)
	if err != nil {
		return "", err
	}
	dir := a.workshopArchive(root)
	var history []workshopSnapshot
	if !rebuild {
		b, err := os.ReadFile(filepath.Join(dir, "installed.json"))
		if err != nil || json.Unmarshal(b, &history) != nil || len(history) == 0 {
			return "", errors.New("no healthy backup; preview with --rebuild")
		}
	}
	entries, err := recoveryCandidates(root, acf, history)
	if err != nil {
		return "", err
	}
	guard := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := a.checkNoGame(); err != nil {
			return err
		}
		if !steamRecoveryOffline() {
			return errors.New("exit Steam completely before Workshop recovery (Windows only)")
		}
		if source.IsLink(root) || source.IsLink(filepath.Dir(root)) {
			return errors.New("linked Workshop root")
		}
		return recoveryGuard(path, raw)
	}
	if err := guard(); err != nil {
		return "", err
	}
	exe, err := a.connectorExe(ctx)
	if err != nil {
		return "", err
	}
	ctx, closeSession := withVerifySession(ctx, len(entries))
	defer closeSession()
	return a.restoreVerified(ctx, root, raw, entries, apply, guard, func(target, id string, pin uint64) (verifyReceipt, error) {
		stage, err := os.MkdirTemp(filepath.Dir(exe), ".archo-tmp-")
		if err != nil {
			return verifyReceipt{}, err
		}
		defer os.RemoveAll(stage)
		return verifyPinned(ctx, exe, stage, target, id, pin, true)
	})
}

func (a *App) restoreVerified(ctx context.Context, root string, raw []byte, entries workshopSnapshot, apply bool, guard func() error, verify func(string, string, uint64) (verifyReceipt, error)) (string, error) {
	path := scan.ACFPathFor(root)
	dir := a.workshopArchive(root)
	var checks []func() error
	var total int64
	report, _ := ctx.Value(recoveryProgressKey{}).(func(int, int, string))
	for i, id := range slices.Sorted(maps.Keys(entries)) {
		if report != nil {
			report(i, len(entries), id)
		}
		target := filepath.Join(root, id)
		stamp, err := recoveryStamp(ctx, target)
		if err != nil {
			return "", err
		}
		check, err := verificationGuard(ctx, target, func() error {
			now, err := recoveryStamp(ctx, target)
			if err != nil {
				return err
			}
			if stamp != now {
				return fmt.Errorf("Workshop files changed during verification: %s", id)
			}
			return nil
		})
		if err != nil {
			return "", err
		}
		checks = append(checks, check)
		item := entries[id]
		pin, _ := revisionNumber(item.Manifest)
		receipt, err := verify(target, id, pin)
		if err != nil {
			return "", fmt.Errorf("verify %s: %w", id, err)
		}
		if receipt.report.Manifest != pin || receipt.report.Damaged != 0 || item.Size != 0 && item.Size != receipt.report.Bytes {
			return "", fmt.Errorf("files for %s do not match the recorded manifest", id)
		}
		item.Size = receipt.report.Bytes
		entries[id] = item
		total += item.Size
		if report != nil {
			report(i+1, len(entries), id)
		}
	}
	updated, err := scan.RestoreInstalled(raw, entries)
	if err != nil {
		return "", err
	}
	for _, check := range checks {
		if err := check(); err != nil {
			return "", err
		}
	}
	if err := guard(); err != nil {
		return "", err
	}
	summary := fmt.Sprintf("%d Workshop items verified (%d bytes) in %s", len(entries), total, root)
	if !apply {
		return summary + "; preview only, use --apply to restore installation records", nil
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	rollback := filepath.Join(dir, fmt.Sprintf("original-%x.acf", sha256.Sum256(raw)))
	if err := writeFileAtomic(rollback, raw); err != nil {
		return "", err
	}
	if err := guard(); err != nil {
		return "", err
	}
	if err := writeFileAtomic(path, updated); err != nil {
		return "", err
	}
	return summary + "; installation records restored. Original: " + rollback, nil
}

// A large library can take minutes to verify. Detect normal file edits and
// linked subfolders, even if the top-level directory itself has not changed.
func recoveryStamp(ctx context.Context, dir string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 || d.IsDir() && source.IsLink(path) {
			return errors.New("linked Workshop content")
		}
		// Directory timestamps can settle late on Windows. Only files carry content.
		if d.IsDir() {
			return nil
		}
		st, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() {
			return errors.New("unexpected Workshop file type")
		}
		fmt.Fprintf(h, "%q %d %d\n", path, st.Size(), st.ModTime().UnixNano())
		return nil
	})
	return string(h.Sum(nil)), err
}

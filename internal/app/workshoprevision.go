package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/vdf"
)

// ReturnWorkshopLatest always resolves Steam's live item, not a cached history page.
func (a *App) ReturnWorkshopLatest(ctx context.Context, ref string) (*PinResult, error) {
	return a.SaveWorkshopVersion(ctx, ref, "latest", true)
}

// SaveWorkshopVersion imports into the backup library. Switching means
// replacing one enabled instance in the active plan, not rewriting Steam.
func (a *App) SaveWorkshopVersion(ctx context.Context, ref, manifest string, switchPlan bool) (*PinResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	return a.saveWorkshopVersion(ctx, ref, manifest, switchPlan, a.fetchWorkshopRevision)
}

func (a *App) fetchWorkshopRevision(ctx context.Context, folder, id string, pin uint64) (string, error) {
	exe, err := a.playerConnector()
	if err != nil {
		return "", err
	}
	run := func(ctx context.Context, exe, dir string, ids []string, op string, gid uint64, emit func(connectorEvent)) error {
		return connectorWithSource(ctx, exe, dir, ids, op, gid, "", "", folder, false, emit)
	}
	_, dir, err := workshopVersionRequest(ctx, run, exe, a.cacheDir("workshop-snapshots"), id, pin, "snapshot")
	return dir, err
}

// The manifest is read only when a player selects a backup; it is not
// part of the scan cache or identity calculation.
type versionOrigin struct {
	scan.Origin
	WorkshopManifest string `json:"workshop_manifest,omitempty"`
}

func backupOrigin(folder string) (versionOrigin, error) {
	var o versionOrigin
	b, err := os.ReadFile(filepath.Join(folder, scan.OriginFile))
	if err != nil {
		return o, err
	}
	err = json.Unmarshal(b, &o)
	return o, err
}

// A backup's item comes from its origin, never a fallback declared by the mod.
func (a *App) workshopVersionItem(ix *Index, m *store.Mod) (string, error) {
	if m == nil || m.Status != identity.Live || ix.ModIsLink(m) || m.Residue {
		return "", fmt.Errorf("expected a live Workshop copy")
	}
	if m.Kind.WorkshopLike() {
		return m.WorkshopID(), nil
	}
	if !m.Kind.Managed() || subscriptionSource(m) {
		return "", fmt.Errorf("not a Workshop version")
	}
	if o, err := backupOrigin(ix.ModDir(m)); err == nil && o.WorkshopID != "" && (a.IsLockSource(ix.Source(m.SourceID)) || historyID(o.WorkshopManifest)) {
		return o.WorkshopID, nil
	} else if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if a.IsLockSource(ix.Source(m.SourceID)) {
		return "", fmt.Errorf("not a Workshop version")
	}
	if ws := m.WorkshopID(); ws != "" {
		return ws, nil
	}
	var shared string
	for _, sibling := range ix.ByLineage[m.LineageID] {
		ws, pin := a.WorkshopBase(ix, sibling.ID)
		if ws == "" || !sibling.Kind.WorkshopLike() && pin == "" {
			continue
		}
		if shared != "" && shared != ws {
			return "", fmt.Errorf("ambiguous Workshop origin")
		}
		shared = ws
	}
	return shared, nil
}

func (a *App) saveWorkshopVersion(ctx context.Context, ref, manifest string, switchPlan bool, fetch func(context.Context, string, string, uint64) (string, error)) (*PinResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if manifest != "latest" {
		if _, err := revisionNumber(manifest); err != nil {
			return nil, err
		}
	}
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(ref, "#") {
		ids, err := workshopIDs([]string{strings.TrimPrefix(ref, "ws:")})
		if err != nil {
			return nil, err
		}
		ref = "ws:" + ids[0]
	}
	m, err := st.Ix.ResolveOne(ref)
	if err != nil {
		return nil, err
	}
	if err := generatedRefusal(st.Ix, m, "copied"); err != nil {
		return nil, err
	}
	id, err := a.workshopVersionItem(st.Ix, m)
	if err != nil {
		return nil, err
	}
	if _, err := revisionNumber(id); err != nil {
		return nil, fmt.Errorf("unknown Workshop item")
	}
	res := &PinResult{From: m}
	if switchPlan {
		if st.Plan == nil || st.List.Index(m.ID) < 0 {
			return nil, fmt.Errorf("switch requires an enabled copy; use backup instead")
		}
		res.Replaced = m
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if manifest == "latest" {
		if _, err := a.playerConnector(); err != nil {
			return nil, err
		}
		details := a.connectorDetails(ctx, []string{id})[id].d
		if details == nil {
			return nil, fmt.Errorf("latest Workshop manifest not confirmed")
		}
		manifest = details.Manifest
	}
	revision, err := a.acquireRevision(ctx, st.Ix, m, id, manifest, fetch)
	if err != nil {
		return nil, err
	}
	defer revision.close()
	res.Reason = "Workshop manifest " + manifest
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	unlock := accounts.Lock(a.LockDir())
	defer unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name := "ws-" + id + "-" + manifest
	if err := a.makeVersionLock(ctx, st, res, name, false, revision.dir, id, manifest); err != nil {
		return res, err
	}
	if res.CopyMod == nil {
		return res, fmt.Errorf("backup not indexed; plan unchanged")
	}
	op := oplog.WorkshopBackup
	if switchPlan {
		if res.Swap == nil {
			return res, nil // already selected; do not log another switch
		}
		op = oplog.WorkshopSwitch
	}
	a.logWorkshopAction(id, res.CopyMod.ID, op, manifest+" ("+revision.from+")", nil)
	return res, nil
}

func revisionNumber(s string) (uint64, error) {
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil || n == 0 || n == ^uint64(0) || strconv.FormatUint(n, 10) != s {
		return 0, fmt.Errorf("no confirmed installed Workshop manifest; refusing to substitute the latest version")
	}
	return n, nil
}

func localRevision(dir, id string) (uint64, error) {
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() || filepath.Base(dir) != id || source.IsLink(dir) {
		return 0, fmt.Errorf("unexpected Workshop folder")
	}
	r, err := subscribe.Read(dir)
	if err == nil {
		if r.Kind != "steamcmd" || r.WorkshopID != id {
			return 0, fmt.Errorf("Workshop record mismatch")
		}
		if r.ConnectorManifest != "" {
			return revisionNumber(r.ConnectorManifest)
		}
	} else if !os.IsNotExist(err) {
		return 0, err
	}
	raw, err := os.ReadFile(scan.ACFPathFor(filepath.Dir(dir)))
	if err != nil {
		return 0, fmt.Errorf("no installed manifest for Workshop %s", id)
	}
	doc, err := vdf.Parse(raw)
	if err != nil {
		return 0, err
	}
	app := doc.Get("AppWorkshop")
	if app.Str("appid") != "294100" {
		return 0, fmt.Errorf("wrong Workshop app")
	}
	return revisionNumber(app.Str("WorkshopItemsInstalled", id, "manifest"))
}

func (a *App) inspectPinned(ctx context.Context, exe, target, id string, pin uint64, check func() error) (out *SubscribeOp, failure error) {
	instance := a.workshopCopyAt(target)
	defer func() { a.logWorkshopAction(id, instance, oplog.WorkshopCheck, strconv.FormatUint(pin, 10), failure) }()
	guard, err := verificationGuard(ctx, target, check)
	if err != nil {
		return nil, err
	}
	run := func(ctx context.Context, exe, dir string, _ []string, _ string, emit func(connectorEvent)) error {
		r, err := verifyPinned(ctx, exe, dir, target, id, pin, true)
		if err != nil {
			return err
		}
		if err := guard(); err != nil {
			return err
		}
		for _, change := range r.changes {
			emit(change)
		}
		emit(r.report)
		return nil
	}
	verifyStage(ctx, "check")
	result, _, err := inspectWorkshop(ctx, run, exe, filepath.Dir(exe), []string{id})
	if err != nil {
		return nil, fmt.Errorf("cannot check installed manifest %d; no upgrade attempted: %w", pin, err)
	}
	for i := range result.Items {
		result.Items[i].Result = strings.ReplaceAll(result.Items[i].Result, "matches current manifest", "matches installed manifest")
	}
	result.Notes = append(result.Notes, fmt.Sprintf("Installed manifest %d. No files or subscriptions changed.", pin))
	return result, nil
}

func (a *App) checkLocalRevision(ctx context.Context, exe, target, id string, repair bool, read func() (uint64, error)) (*SubscribeOp, error) {
	pin, err := read()
	if err != nil {
		return nil, err
	}
	check := func() error {
		now, err := read()
		if err != nil {
			return err
		}
		if now != pin {
			return fmt.Errorf("installed revision changed")
		}
		return nil
	}
	if !repair {
		return a.inspectPinned(ctx, exe, target, id, pin, check)
	}
	if err = a.checkNoGame(); err != nil {
		return nil, err
	}
	return a.restorePinned(ctx, exe, id, target, pin, check, check)
}

func workshopChecks(ctx context.Context, ids []string, repair bool, one func(string) (*SubscribeOp, error)) (*SubscribeOp, error) {
	out := &SubscribeOp{Action: "verify Steam Workshop"}
	if repair {
		out.Action = "repair and verify Workshop"
	}
	var failures []error
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return out, errors.Join(append(failures, err)...)
		}
		op, err := one(id)
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", id, err))
			out.Items = append(out.Items, SubscribeItem{ID: id, FailureKind: "workshop", Name: "Workshop " + id, Result: "failed: " + err.Error()})
			continue
		}
		for _, item := range op.Items {
			item.ID = id
			out.Items = append(out.Items, item)
		}
		for _, note := range op.Notes {
			out.Notes = append(out.Notes, id+": "+note)
		}
	}
	return out, errors.Join(failures...)
}

type copyProgressKey struct{}

// VerifyProgress describes one selected copy, not nested connector requests.
type VerifyProgress struct {
	Ref, Stage string
	Check      *WorkshopCheck
	Err        error
}

func WithCopyProgress(ctx context.Context, report func(VerifyProgress)) context.Context {
	return context.WithValue(ctx, copyProgressKey{}, report)
}

type verifyStageKey struct{}

func verifyStage(ctx context.Context, stage string) {
	if send, ok := ctx.Value(verifyStageKey{}).(func(string)); ok {
		send(stage)
	}
}

// CheckWorkshopCopies also accepts exact instance refs for recorded versions.
// Numeric IDs always mean a Steam subscription, not another copy of the same ID.
func (a *App) CheckWorkshopCopies(ctx context.Context, refs []string, repair bool) (*SubscribeOp, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var ids []string
	seen := map[string]bool{}
	for _, ref := range refs {
		if !strings.HasPrefix(ref, "#") {
			v, err := workshopIDs([]string{ref})
			if err != nil {
				return nil, err
			}
			ref = v[0]
		}
		if !seen[ref] {
			seen[ref] = true
			ids = append(ids, ref)
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("give a Workshop copy")
	}
	ctx, closeBatch := withVerifySession(ctx, len(ids))
	defer closeBatch()
	report, _ := ctx.Value(copyProgressKey{}).(func(VerifyProgress))
	return workshopChecks(ctx, ids, repair, func(ref string) (op *SubscribeOp, failure error) {
		ctx := ctx
		if report != nil {
			send := func(stage string) { report(VerifyProgress{Ref: ref, Stage: stage}) }
			ctx = context.WithValue(ctx, verifyStageKey{}, send)
			send("prepare")
			defer func() {
				event := VerifyProgress{Ref: ref, Stage: "done", Err: failure}
				if op != nil && len(op.Items) > 0 {
					event.Check = op.Items[0].WorkshopCheck
				}
				report(event)
			}()
		}
		id := ref
		if strings.HasPrefix(ref, "#") {
			ix, err := a.Index()
			if err != nil {
				return nil, err
			}
			m, err := ix.ResolveOne(ref)
			if err != nil {
				return nil, err
			}
			target := ix.ModDir(m)
			if m.Status != identity.Live || ix.ModIsLink(m) || m.Residue {
				return nil, fmt.Errorf("linked Workshop copy")
			}
			if m.Kind.Managed() && !m.Kind.WorkshopLike() && !subscriptionSource(m) {
				unlock := accounts.Lock(target)
				defer unlock()
				src := ix.Source(m.SourceID)
				if src == nil || !samePath(filepath.Dir(target), src.Root) || !samePath(filepath.Join(src.Root, m.Rel), target) ||
					a.IsLockSource(src) && !samePath(filepath.Dir(target), a.LockDir()) {
					return nil, fmt.Errorf("not a Workshop version backup")
				}
				ws, read, err := recordedCopyRevision(target)
				if err != nil {
					return nil, err
				}
				exe, err := a.connectorExe(ctx)
				if err != nil {
					return nil, err
				}
				return a.checkLocalRevision(ctx, exe, target, ws, repair, read)
			}
			id = m.WorkshopID()
			if m.Kind == source.SteamCMD && samePath(target, filepath.Join(a.steamCMDContentRoot(), id)) {
				return a.verifyWorkshop(ctx, []string{id}, repair)
			}
			if m.Kind != source.Workshop {
				return nil, fmt.Errorf("unsupported Workshop source")
			}
		}
		if repair {
			return a.RepairSteamWorkshop(ctx, id)
		}
		return a.VerifySteamWorkshop(ctx, id)
	})
}

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
)

func inspectWorkshop(ctx context.Context, run connectorRunner, helper, base string, ids []string) (*SubscribeOp, []string, error) {
	op := &SubscribeOp{Action: "verify Workshop"}
	dir, err := os.MkdirTemp(base, ".archo-tmp-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(dir)
	var total, local int64
	var changed []string
	for start := 0; start < len(ids); start += workshopBatchSize {
		batch := ids[start:min(start+workshopBatchSize, len(ids))]
		results := map[string]connectorEvent{}
		err = run(ctx, helper, dir, batch, "verify", func(e connectorEvent) {
			if e.Stage == "difference" && len(op.Notes) < 100 {
				op.Notes = append(op.Notes, fmt.Sprintf("%d %s: %q", e.ID, e.Kind, e.Name))
			}
			if e.Stage == "verified" && e.Bytes > 0 && e.Reused >= 0 && e.Reused <= e.Bytes && e.Damaged >= 0 {
				results[strconv.FormatUint(e.ID, 10)] = e
			}
		})
		if err != nil {
			return op, nil, fmt.Errorf("Workshop verification failed: %w", err)
		}
		for _, id := range batch {
			e, ok := results[id]
			if !ok {
				return op, nil, fmt.Errorf("no verified manifest result for Workshop %s", id)
			}
			total += e.Bytes
			local += e.Reused
			result := "matches current manifest"
			if e.Damaged > 0 || e.Bytes != e.Reused {
				changed = append(changed, id)
				result = fmt.Sprintf("%d missing or changed files", e.Damaged)
			}
			if e.Files > 0 {
				result = fmt.Sprintf("%d files checked; %s", e.Files, result)
			}
			op.Items = append(op.Items, SubscribeItem{WorkshopCheck: &WorkshopCheck{Manifest: strconv.FormatUint(e.Manifest, 10), Files: e.Files, Damaged: e.Damaged, MissingBytes: e.Bytes - e.Reused}, Name: "Workshop " + id, Result: fmt.Sprintf("%s; %d bytes to fetch before compression", result, e.Bytes-e.Reused)})
		}
	}
	if len(op.Notes) == 100 {
		op.Notes = append(op.Notes, "Showing up to 100 file differences.")
	}
	op.Notes = append(op.Notes, fmt.Sprintf("%d of %d items need repair or update. %.2f MiB total, %.2f MiB reusable, %.2f MiB missing before compression and deduplication.", len(changed), len(ids), float64(total)/(1<<20), float64(local)/(1<<20), float64(total-local)/(1<<20)))
	return op, changed, nil
}

// VerifyWorkshop checks the installed revision, never upgrades a copy as a repair.
func (a *App) VerifyWorkshop(inputs []string, repair bool) (*SubscribeOp, error) {
	return a.verifyWorkshop(context.Background(), inputs, repair)
}

func (a *App) verifyWorkshop(ctx context.Context, inputs []string, repair bool) (*SubscribeOp, error) {
	ids, err := workshopIDs(inputs)
	if err != nil {
		return nil, err
	}
	ctx, closeBatch := withVerifySession(ctx, len(ids))
	defer closeBatch()
	exe, err := a.connectorExe(ctx)
	if err != nil {
		return nil, err
	}
	tool, _ := a.findTool("steamcmd")
	unlock := accounts.Lock(a.workshopLockKey(tool))
	defer unlock()
	return workshopChecks(ctx, ids, repair, func(id string) (*SubscribeOp, error) {
		target := filepath.Join(a.steamCMDContentRoot(), id)
		read := func() (uint64, error) { return localRevision(target, id) }
		return a.checkLocalRevision(ctx, exe, target, id, repair, read)
	})
}

// VerifySteamWorkshop reads the registered Steam copy, never the managed
// download with the same ID. All staging stays in the Connector cache.
func (a *App) VerifySteamWorkshop(ctx context.Context, id string) (*SubscribeOp, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ix, err := a.Index()
	if err != nil {
		return nil, err
	}
	library, err := ix.steamVerifyLibrary(id)
	if err != nil {
		return nil, err
	}
	if a.steamWorkshopBusy() {
		return nil, fmt.Errorf("wait for Steam to finish updating Workshop files")
	}
	root := filepath.Join(library, "steamapps", "workshop", "content", "294100")
	unlock := accounts.Lock(filepath.Join(root, id))
	defer unlock()
	pin, err := steamRecordedManifest(root, id, 0, false)
	if err != nil {
		return nil, err
	}
	exe, err := a.connectorExe(ctx)
	if err != nil {
		return nil, err
	}
	return a.inspectPinned(ctx, exe, filepath.Join(root, id), id, pin, func() error {
		if a.steamWorkshopBusy() {
			return fmt.Errorf("Steam started an update")
		}
		_, err := steamRecordedManifest(root, id, pin, false)
		return err
	})
}

func (ix *Index) steamVerifyLibrary(id string) (string, error) {
	if !isDigits(id) || id == "" {
		return "", fmt.Errorf("expected a numeric Workshop ID")
	}
	var library string
	for _, m := range ix.Mods {
		if m.Kind != source.Workshop || m.Status != identity.Live || m.WorkshopID() != id {
			continue
		}
		s := ix.Source(m.SourceID)
		if library != "" || s == nil || s.Kind != source.Workshop || m.Residue || !ix.CanResubscribe(m) || ix.ModIsLink(m) {
			return "", fmt.Errorf("expected one active unlinked Steam Workshop copy of %s", id)
		}
		library = filepath.Clean(filepath.Join(s.Root, "..", "..", "..", ".."))
		folder := filepath.Join(library, "steamapps", "workshop", "content", "294100", id)
		if !filepath.IsAbs(library) || !samePath(folder, ix.ModDir(m)) || !samePath(folder, filepath.Join(s.Root, id)) {
			return "", fmt.Errorf("unexpected Steam Workshop folder")
		}
	}
	if library == "" {
		return "", fmt.Errorf("no installed Steam Workshop copy of %s", id)
	}
	return library, nil
}

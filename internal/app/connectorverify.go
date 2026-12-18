package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/ToumanLin/RimArcho/internal/accounts"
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
			op.Items = append(op.Items, SubscribeItem{Name: "Workshop " + id, Result: fmt.Sprintf("%s; %d bytes to fetch before compression", result, e.Bytes-e.Reused)})
		}
	}
	op.Notes = append(op.Notes, fmt.Sprintf("%d of %d items need repair or update. %.2f MiB total, %.2f MiB reusable, %.2f MiB missing before compression and deduplication.", len(changed), len(ids), float64(total)/(1<<20), float64(local)/(1<<20), float64(total-local)/(1<<20)))
	return op, changed, nil
}

// VerifyWorkshop checks the configured SteamCMD library only. Never repair
// following a partial check. An explicit repair uses the normal import guards
// and verifies again: a SteamCMD success message alone is not proof of repair.
func (a *App) VerifyWorkshop(inputs []string, repair bool) (*SubscribeOp, error) {
	ids, err := workshopIDs(inputs)
	if err != nil {
		return nil, err
	}
	if a.Store == nil || a.Store.Meta("cfg:workshop.engine") != "connector" {
		return nil, fmt.Errorf("select the Workshop Connector first")
	}
	if p := a.Store.Meta("cfg:network.proxy"); p != "" && p != "system" {
		return nil, fmt.Errorf("Workshop verification requires system network settings")
	}
	exe, ok := a.findTool("steamcmd")
	if !ok || exe == "" {
		return nil, fmt.Errorf("install SteamCMD first")
	}
	root := a.steamCMDContentRoot()
	for _, id := range ids {
		path := filepath.Join(root, id)
		if info, err := os.Lstat(path); err != nil || !info.IsDir() || source.IsLink(path) {
			return nil, fmt.Errorf("expected an installed, unlinked Workshop folder: %s", path)
		}
	}
	ctx := context.Background()
	helper, err := a.connectorExe(ctx)
	if err != nil {
		return nil, err
	}
	check := func(list []string) (*SubscribeOp, []string, error) {
		unlock := accounts.Lock(exe)
		defer unlock()
		return inspectWorkshop(ctx, connectorProcess, helper, a.SteamCMDModsDir(), list)
	}
	op, changed, err := check(ids)
	if err != nil || !repair || len(changed) == 0 {
		return op, err
	}
	update, err := a.downloadWorkshopGroup(changed, root, workshopAccount{account: "anonymous"}, false, true)
	if err != nil {
		return update, err
	}
	checked, left, err := check(changed)
	if err != nil {
		return checked, err
	}
	if len(left) > 0 {
		return checked, fmt.Errorf("%d items still differ from Steam after repair", len(left))
	}
	checked.Action = "repaired and verified Workshop"
	return checked, nil
}

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

type revisionFetch func(context.Context, string, string, uint64) (string, error)

type revisionFiles struct {
	dir, from, digest string
}

func (r revisionFiles) close() { os.RemoveAll(filepath.Dir(r.dir)) }

// Only content we previously received for this exact item and manifest may
// bypass RSC. A manifest alone does not prove that a player never edited a
// backup. Check the private staged bytes, not just the donor before copying.
func (a *App) acquireRevision(ctx context.Context, ix *Index, m *store.Mod, ws, manifest string, fetch revisionFetch) (*revisionFiles, error) {
	pin, err := revisionNumber(manifest)
	if err != nil {
		return nil, err
	}
	base := a.cacheDir("workshop-snapshots")
	key := "workshop:content:" + ws + ":" + manifest
	known := a.Store.Meta(key)
	basis := ix.ModDir(m)
	for _, donor := range ix.Mods {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if donor.LineageID != m.LineageID && donor.WorkshopID() != ws {
			continue
		}
		item, current := a.WorkshopBase(ix, donor.ID)
		if item != ws || current != manifest {
			continue
		}
		basis = ix.ModDir(donor)
		// Without a prior digest RSC can still reuse matching chunks.
		if known == "" {
			continue
		}
		local, err := a.stageRevision(ctx, base, basis, ws, manifest, known)
		if err != nil {
			return nil, err
		}
		if local != nil {
			local.from = "local " + ix.Ref(donor.ID)
			return local, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir, err := fetch(ctx, basis, ws, pin)
	if err != nil {
		return nil, err
	}
	parent := filepath.Dir(dir)
	if filepath.Base(dir) != ws || !strings.HasPrefix(filepath.Base(parent), ws+"-"+manifest+"-") || !samePath(filepath.Dir(parent), base) || source.IsLink(base) || source.IsLink(parent) || source.IsLink(dir) || source.AboutState(dir) != source.AboutPresent {
		return nil, fmt.Errorf("unexpected Workshop snapshot path")
	}
	r := &revisionFiles{dir: dir, from: "RSC"}
	_, r.digest, err = copyDigest(dir)
	if err = errors.Join(err, ctx.Err()); err != nil {
		r.close()
		return nil, err
	}
	// This is a cache hint only. Losing it means a future transfer must go through RSC.
	_ = a.Store.SetMeta(key, r.digest)
	return r, nil
}

func (a *App) stageRevision(ctx context.Context, base, basis, ws, manifest, known string) (*revisionFiles, error) {
	if source.IsLink(base) {
		return nil, fmt.Errorf("Workshop snapshot cache must not be a link")
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		return nil, err
	}
	parent, err := os.MkdirTemp(base, ws+"-"+manifest+"-")
	if err != nil {
		return nil, err
	}
	r := &revisionFiles{dir: filepath.Join(parent, ws)}
	copy := &CopyResult{generated: a.generatedIn(basis), onFile: func(int64) error { return ctx.Err() }}
	if err = copyTree(basis, basis, r.dir, "", copy); err != nil {
		r.close()
		return nil, err
	}
	_, r.digest, err = copyDigest(r.dir)
	if err != nil || len(copy.Skipped) > 0 || r.digest != known || ctx.Err() != nil {
		r.close()
		return nil, errors.Join(err, ctx.Err())
	}
	return r, nil
}

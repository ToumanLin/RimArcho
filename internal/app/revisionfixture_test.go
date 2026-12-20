package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

// FixtureRevisionMiss never contacts RSC. It distinguishes a real cache
// miss from supplying modified content as an exact local revision.
func (a *App) FixtureRevisionMiss(ctx context.Context, ref string, miss error) error {
	_, err := a.replaceWorkshopVersion(ctx, ref, "87", func(context.Context, string, string, uint64) (string, error) { return "", miss })
	return err
}

func (a *App) FixtureInterruptRevision(ref string, published bool) error {
	t, err := a.revisionTarget(context.Background(), ref, "87")
	if err != nil {
		return err
	}
	files, err := a.acquireRevision(context.Background(), t.before.Ix, t.mod, t.ws, "87", func(context.Context, string, string, uint64) (string, error) {
		return "", errors.New("missing local fixture")
	})
	if err != nil {
		return err
	}
	defer files.close()
	stage, err := os.MkdirTemp(filepath.Dir(t.dir), ".archo-revision-")
	if err != nil {
		return err
	}
	if err = a.prepareRevision(context.Background(), t, files, stage, &PinResult{}); err != nil {
		return err
	}
	if err = a.beginRevision(t, stage, files.digest, ""); err != nil {
		return err
	}
	if err = renameNoReplace(t.dir, stage+".archo-old"); err != nil || !published {
		return err
	}
	if err = renameNoReplace(stage, t.dir); err != nil {
		return err
	}
	return a.Store.SetMeta(pausePrefix+t.mod.ID, "87")
}

func (a *App) FixtureRevisionChecks(automatic bool) ([]string, error) {
	_, ids, err := a.workshopCheckTargets(LibSteamCMD, automatic)
	return ids, err
}

func (a *App) FixtureRevisionChanged(ref string, change func()) error {
	ctx := context.Background()
	t, err := a.revisionTarget(ctx, ref, "87")
	if err != nil {
		return err
	}
	change()
	return a.recheckRevision(ctx, t)
}

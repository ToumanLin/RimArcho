package app_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/textures"
)

// A failed stat must not erase a DDS record during counting or cleanup (10 §2).
func TestTextureOwnershipReadError(t *testing.T) {
	t.Parallel()
	e, _, dir := texSetup(t)
	dir = realDir(dir)
	row := store.TextureFile{InstanceID: one(t, e, "Textured").ID, ModDir: dir, Path: filepath.Join(dir, "bad\x00.dds"), Pending: true}
	if err := e.App.Store.PutTextureFiles([]store.TextureFile{row}); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		rows, err := e.App.Store.TextureFilesIn(dir)
		if err != nil || len(rows) != 1 {
			t.Fatalf("ownership lost: %+v %v", rows, err)
		}
	}
	r, err := e.App.TextureStatus(nil, app.TexAll, textures.Options{})
	if err == nil && r.Mods[0].Err == "" {
		t.Error("count did not report stat error")
	}
	check()
	if _, err := e.App.CleanTextures(nil, app.TexAll, false); err == nil {
		t.Error("clean did not report stat error")
	}
	check()
}

// Equal file sizes do not prove ownership after another tool rewrites a DDS (10 §2).
func TestTextureCleanupChanged(t *testing.T) {
	t.Parallel()
	e, _, dir := texSetup(t)
	if _, err := e.App.OptimizeTextures(app.TextureRun{Scope: app.TexAll}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "Textures", "Things", "A.dds")
	touch(t, p, e.Now().Add(-24*time.Hour))
	r, err := e.App.CleanTextures(nil, app.TexAll, false)
	if err != nil || r.Files != 2 || r.Left != 1 || !exists(p) {
		t.Fatalf("changed file deleted: %+v %v", r, err)
	}
}

// A failed conversion cleanup must keep ownership until a retry succeeds (10 §2).
func TestTextureOrphanRetry(t *testing.T) {
	t.Parallel()
	e, _, dir := texSetup(t)
	dir = realDir(dir)
	if _, err := e.App.OptimizeTextures(app.TextureRun{Scope: app.TexAll}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "1.5", "Textures", "Things", "B.dds")
	if err := os.Remove(filepath.Join(filepath.Dir(p), "B.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.Store.DB.Exec("CREATE TRIGGER deny_delete BEFORE DELETE ON texture_file BEGIN SELECT RAISE(ABORT, 'locked'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.OptimizeTextures(app.TextureRun{Scope: app.TexAll}); err == nil {
		t.Fatal("ignored ledger error")
	}
	if _, err := e.App.Store.DB.Exec("DROP TRIGGER deny_delete"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.CleanTextures(nil, app.TexAll, false); err != nil {
		t.Fatal(err)
	}
	if rows, err := e.App.Store.TextureFilesIn(dir); err != nil || len(rows) != 0 {
		t.Fatalf("retry: %+v %v", rows, err)
	}
}

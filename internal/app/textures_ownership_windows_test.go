package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// An open orphan is still ours on the next cleanup (10 §2).
func TestTextureOrphanLocked(t *testing.T) {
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
	// Windows opens this handle without FILE_SHARE_DELETE.
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := e.App.OptimizeTextures(app.TextureRun{Scope: app.TexAll}); err == nil {
		t.Error("ignored locked orphan")
	}
	if rows, err := e.App.Store.TextureFilesIn(dir); err != nil || len(rows) != 3 || !exists(p) {
		t.Fatalf("ownership lost: %+v %v", rows, err)
	}
	if r, err := e.App.CleanTextures(nil, app.TexAll, false); err == nil || r.Failed != 1 || r.Files != 2 {
		t.Fatalf("partial clean: %+v %v", r, err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if r, err := e.App.CleanTextures(nil, app.TexAll, false); err != nil || r.Files != 1 || exists(p) {
		t.Fatalf("retry: %+v %v", r, err)
	}
}

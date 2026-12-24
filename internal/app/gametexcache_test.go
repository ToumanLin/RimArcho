package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
)

func cacheFile(t *testing.T, p string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestRule10TextureCacheCleanup: the texture cache page lists each data folder's RimWorld 1.7
// cache; cleaning moves to the recycle bin, each with an operation log row (02 §3), only the
// old versions an update left (versions no installs file names) and the whole cache of a data
// folder whose pack or Game Config is gone (found through launch records), and nothing else
// in any data folder (10 §2). No other TextureCache folder is on the recycle bin's list.
func TestRule10TextureCacheCleanup(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	e.MustRun("env", "add", "own16", "--like", "main", "--saves", "own")
	main := filepath.Join(e.UserData, "TextureCache")
	cacheFile(t, filepath.Join(main, "v47", "bc7f", "Core-1.zip"), 4000)
	cacheFile(t, filepath.Join(main, "v23", "bc7f", "Core-1.zip"), 1000)
	cacheFile(t, filepath.Join(main, "installs", "abc"), 0)
	os.WriteFile(filepath.Join(main, "installs", "abc"), []byte("v47\nC:\\Games\\RimWorld\\Data\\Core\n"), 0o644)
	gone := filepath.Join(t.TempDir(), "old pack", "userdata")
	cacheFile(t, filepath.Join(gone, "TextureCache", "v47", "bc7f", "Mod-2.zip"), 700)
	cacheFile(t, filepath.Join(gone, "Saves", "colony.rws"), 10)
	if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: "x", UserDataRoot: gone, Method: "pack:old pack", EnvName: "Main", Started: e.Now()}); err != nil {
		t.Fatal(err)
	}

	r, err := e.App.TextureCaches()
	if err != nil {
		t.Fatal(err)
	}
	var mainRow, goneRow *app.TextureCacheFolder
	for _, f := range r.Folders {
		switch {
		case strings.EqualFold(f.Data, e.UserData):
			mainRow = f
		case strings.EqualFold(f.Data, gone):
			goneRow = f
		}
	}
	for _, f := range r.Folders { // a 1.6 config never makes a cache: no "none" row (VM round 2026-12-23)
		if f.Name == "own16" {
			t.Fatalf("a 1.6 config without a cache is listed: %+v", f)
		}
	}
	if mainRow == nil || mainRow.Kind != app.CacheGame || goneRow == nil || goneRow.Kind != app.CacheGone || goneRow.Name != "old pack" {
		t.Fatalf("folders: %+v", r.Folders)
	}
	if mainRow.Bytes() < 5000 || mainRow.Cleanable() != 1000 || goneRow.Cleanable() != 700 || r.Clean != 1700 {
		t.Fatalf("sizes: main %d/%d gone %d total clean %d", mainRow.Bytes(), mainRow.Cleanable(), goneRow.Cleanable(), r.Clean)
	}

	dry, err := e.App.CleanTextureCaches(true)
	if err != nil || dry.Removed != 0 || dry.Clean != 1700 {
		t.Fatal("dry run:", dry, err)
	}
	if _, err := os.Stat(filepath.Join(main, "v23")); err != nil {
		t.Fatal("a dry run deleted:", err)
	}
	var binned []string
	e.App.TrashFunc = func(p string) error { binned = append(binned, p); return e.Recycle(p) }
	done, err := e.App.CleanTextureCaches(false)
	if err != nil || done.Removed != 1700 {
		t.Fatal("clean:", done, err)
	}
	if len(binned) != 2 {
		t.Fatalf("to the recycle bin: %v", binned)
	}
	if out := e.MustRun("ops", "--op", "trash"); strings.Count(out, "TextureCache") < 2 {
		t.Fatalf("no operation log rows for the clean-up:\n%s", out)
	}
	if err := e.App.ToTrash(filepath.Join(main, "v47")); err != nil {
		t.Fatalf("a version folder of a known data folder: %v", err)
	}
	stray := filepath.Join(t.TempDir(), "TextureCache", "v1")
	cacheFile(t, filepath.Join(stray, "x.zip"), 1)
	if err := e.App.ToTrash(stray); !errors.Is(err, app.ErrNotInTrashList) {
		t.Fatalf("a TextureCache folder outside every data folder: %v", err)
	}
	cacheFile(t, filepath.Join(main, "v47", "bc7f", "Core-1.zip"), 4000)
	for p, want := range map[string]bool{
		filepath.Join(main, "v47", "bc7f", "Core-1.zip"): true,
		filepath.Join(main, "installs", "abc"):           true,
		filepath.Join(main, "v23"):                       false,
		filepath.Join(gone, "TextureCache"):              false,
		filepath.Join(gone, "Saves", "colony.rws"):       true,
	} {
		if _, err := os.Stat(p); (err == nil) != want {
			t.Errorf("%s: exists %v, want %v", p, err == nil, want)
		}
	}
	// the game's own folder is never "gone", whatever a launch record says
	e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: "y", UserDataRoot: e.UserData, Method: "pack:z", Started: e.Now()})
	r, _ = e.App.TextureCaches()
	for _, f := range r.Folders {
		if f.Kind == app.CacheGone && strings.EqualFold(f.Data, e.UserData) {
			t.Fatal("the Game Config's folder counted as gone")
		}
	}
}

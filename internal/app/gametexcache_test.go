package app_test

import (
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
// cache; cleaning deletes only the old versions an update left (versions no installs file
// names) and the whole cache of a data folder whose pack or Game Config is gone (found through
// launch records), and nothing else in any data folder (10 §2).
func TestRule10TextureCacheCleanup(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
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
	done, err := e.App.CleanTextureCaches(false)
	if err != nil || done.Removed != 1700 {
		t.Fatal("clean:", done, err)
	}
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

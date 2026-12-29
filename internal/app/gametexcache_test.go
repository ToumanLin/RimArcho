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

// TestRule02TestRunTextureCachesTrash: the texture cache page lists the caches of the test
// runs, of the run without Mods and of the resident session (20 §2) under their Game Config,
// and a gone one's as gone. The ordinary clean-up takes none of a live Game Config's; the test
// runs' clean-up moves only theirs to the recycle bin. A test folder reached through a link is
// neither listed nor on the recycle bin's list: it may lead to the player's own cache (02 §3).
func TestRule02TestRunTextureCachesTrash(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	envs, err := e.App.Store.Envs()
	if err != nil || len(envs) == 0 {
		t.Fatal(envs, err)
	}
	base := filepath.Join(e.Home, "tests", envs[0].ID)
	own := []string{filepath.Join(base, "userdata"), filepath.Join(base, "baseline-data"), filepath.Join(base, "resident", "userdata")}
	for _, d := range own {
		cacheFile(t, filepath.Join(d, "TextureCache", "v47", "bc7f", "A-1.zip"), 100)
		cacheFile(t, filepath.Join(d, "Saves", "x.rws"), 5)
	}
	gone := filepath.Join(e.Home, "tests", "gone-config", "userdata")
	cacheFile(t, filepath.Join(gone, "TextureCache", "v47", "bc7f", "A-1.zip"), 30)
	player := filepath.Join(e.UserData, "TextureCache", "v47", "bc7f", "Core-1.zip")
	cacheFile(t, player, 7000)
	outside := filepath.Join(t.TempDir(), "data")
	cacheFile(t, filepath.Join(outside, "TextureCache", "v47", "x.zip"), 11)
	for id, target := range map[string]string{"linked-player": e.UserData, "linked-outside": outside} {
		if err := os.MkdirAll(filepath.Join(e.Home, "tests", id), 0o755); err != nil {
			t.Fatal(err)
		}
		e.Junction(filepath.Join(e.Home, "tests", id, "userdata"), target)
	}

	r, err := e.App.TextureCaches()
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, f := range r.Folders {
		kinds[f.Kind]++
		if f.Kind == app.CacheTest && f.Name != envs[0].Name {
			t.Errorf("a test folder without its Game Config's name: %+v", f)
		}
	}
	if kinds[app.CacheTest] != 3 || kinds[app.CacheGone] != 1 || r.Tests != 300 || r.Clean != 30 {
		t.Fatalf("folders %v, tests %d, clean %d", kinds, r.Tests, r.Clean)
	}
	for _, p := range []string{
		filepath.Join(e.Home, "tests", "linked-outside", "userdata", "TextureCache"),
		filepath.Join(own[0], "Saves"), own[0], base,
		filepath.Join(own[0], "TextureCache", "v47", "bc7f"),
		filepath.Join(base, "runs", "TextureCache"),
	} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := e.App.ToTrash(p); !errors.Is(err, app.ErrNotInTrashList) {
			t.Errorf("%s: %v, want it refused", p, err)
		}
	}

	var binned []string
	e.App.TrashFunc = func(p string) error { binned = append(binned, p); return e.Recycle(p) }
	if r, err := e.App.CleanTextureCaches(false); err != nil || r.Removed != 30 || len(binned) != 1 {
		t.Fatalf("the ordinary clean-up: %+v %v %v", r, err, binned)
	}
	if r, err := e.App.CleanTestTextureCaches(true); err != nil || r.Removed != 0 || len(binned) != 1 {
		t.Fatalf("a dry run: %+v %v %v", r, err, binned)
	}
	if r, err := e.App.CleanTestTextureCaches(false); err != nil || r.Removed != 300 || len(binned) != 4 {
		t.Fatalf("the test runs' clean-up: %+v %v %v", r, err, binned)
	}
	for _, d := range own {
		if _, err := os.Stat(filepath.Join(d, "TextureCache")); !os.IsNotExist(err) {
			t.Errorf("%s keeps its cache: %v", d, err)
		}
		if _, err := os.Stat(filepath.Join(d, "Saves", "x.rws")); err != nil {
			t.Error("more than the cache went:", err)
		}
	}
	for _, p := range []string{player, filepath.Join(outside, "TextureCache", "v47", "x.zip")} {
		if _, err := os.Stat(p); err != nil {
			t.Error("a cache outside the test folders went:", err)
		}
	}
	// a running game may be writing its cache
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 7} }
	if _, err := e.App.CleanTestTextureCaches(false); !errors.Is(err, app.ErrGameRuns) {
		t.Fatalf("with the game running: %v", err)
	}
}

// A cache that cannot be listed is neither absent nor clean (10 §2).
func TestTextureCacheUnreadable(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	e.WriteFile(filepath.Join(e.UserData, "TextureCache"), "not a directory")
	r, err := e.App.TextureCaches()
	if out := e.MustRun("textures", "cache"); !strings.Contains(out, "TextureCache") {
		t.Errorf("missing cache read failure: %s", out)
	}
	if err != nil || len(r.Folders) != 1 || r.Bytes != 0 || r.Folders[0].Err == nil || r.Folders[0].Bakes {
		t.Errorf("cache report: %+v %v", r, err)
	}
	if _, err := e.App.CleanTextureCaches(false); err == nil {
		t.Error("clean claimed success")
	}
	if _, err := e.App.CleanTestTextureCaches(false); err != nil {
		t.Errorf("unrelated test cleanup: %v", err)
	}
}

package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// Can it run asks for the managed folders on every build. One call reads each table once
// (folderFacts); nothing is kept between calls: a setting another process writes and a
// folder that appears or goes show at the next call, and each row's path is what the
// folder's own function says.
func TestManagedDirectoriesNeverStale(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	other, err := e.ChildApp()
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	row := func(id string) app.ManagedDirectory {
		t.Helper()
		ds, err := e.App.ManagedDirectories()
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range ds {
			if d.ID == id {
				return d
			}
		}
		t.Fatalf("no row %s", id)
		return app.ManagedDirectory{}
	}
	agree := func() {
		t.Helper()
		for id, dir := range map[string]string{"lock": e.App.LockDir(), "source": e.App.SourceDir(), "packs": e.App.PacksDir(), "monitor": e.App.MonitorDir(),
			app.SubscribedLabel: e.App.SubscribedDir(), app.SteamCMDModsID: e.App.SteamCMDModsDir(), app.SaveBackupsID: e.App.SaveBackupDir(), "steamcmd-tool": e.App.SteamCMDDir()} {
			if d := row(id); d.Path != dir {
				t.Errorf("%s: row %q, folder %q", id, d.Path, dir)
			}
		}
	}
	agree()
	dir := filepath.Join(t.TempDir(), "packs")
	if err := other.Store.SetMeta("cfg:pack.dir", dir); err != nil {
		t.Fatal(err)
	}
	if d := row("packs"); d.Path != dir || d.Status != "missing" {
		t.Fatalf("another process set the folder: %+v", d)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if d := row("packs"); d.Status != "ok" {
		t.Fatalf("the folder was made: %+v", d)
	}
	if err := other.Store.SetMeta("cfg:local.dir", filepath.Join(t.TempDir(), "local")); err != nil {
		t.Fatal(err)
	}
	agree()
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if d := row("packs"); d.Status != "missing" {
		t.Fatalf("the folder was removed: %+v", d)
	}
}

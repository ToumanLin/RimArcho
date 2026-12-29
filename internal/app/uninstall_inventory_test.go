package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// Run the same recursive deletions as the Windows script, after the database closes.
func (f *unFix) checkRefused(t *testing.T, folder, file, want string) {
	t.Helper()
	_, err := f.App.Uninstall(app.UninstallOptions{}, nil)
	if !errors.Is(err, app.ErrUninstallBlocked) || !strings.Contains(err.Error(), folder) {
		t.Errorf("expected refusal naming %s, got %v", folder, err)
	}
	f.App.Close()
	if f.after != nil {
		app.RunAfterExit(*f.after)
		t.Error("scheduled parent cleanup")
	}
	if got := readFile(t, file); got != want {
		t.Fatalf("%s changed: %q", file, got)
	}
}

// 02 §2–3: an unknown pack must survive uninstall with its saves.
func TestUninstallKeepsUnknownPack(t *testing.T) {
	for _, manifest := range []string{"{", `{"format":999}`, ""} {
		f := uninstallFixture(t)
		dir := filepath.Join(f.App.PacksDir(), "Colony")
		save := filepath.Join(dir, "userdata", "Saves", "one.rws")
		f.WriteFile(save, "colony")
		if manifest != "" {
			f.WriteFile(filepath.Join(dir, "pack.json"), manifest)
		}
		p, err := f.App.PlanUninstall(app.UninstallOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if p.Blocked() == nil || !strings.Contains(p.Problem, dir) {
			t.Errorf("preview: %q", p.Problem)
		}
		f.checkRefused(t, dir, save, "colony")
	}
}

// 02 §2–3: a single failed listing after preview must stop all parent cleanup.
func TestUninstallInventoryFailure(t *testing.T) {
	for _, kind := range []string{"packs", "saves", "backups"} {
		t.Run(kind, func(t *testing.T) {
			f := uninstallFixture(t)
			dir, file, want := f.App.PacksDir(), filepath.Join("P1", "userdata", "Saves", "pack.rws"), "a pack save"
			switch kind {
			case "saves":
				dir, file, want = f.App.OwnSavesRoot(), filepath.Join("old", "Saves", "colony.rws"), "a save"
			case "backups":
				dir, file, want = f.App.SaveBackupDir(), filepath.Join("20261020-120000", "colony.rws"), "a backup"
			}
			p, err := f.App.PlanUninstall(app.UninstallOptions{})
			if err != nil || p.Blocked() != nil {
				t.Fatal("preview failed", err)
			}
			failed := false
			f.App.UninstallReadDir = func(path string) ([]os.DirEntry, error) {
				if path == dir && !failed {
					failed = true
					return nil, os.ErrPermission
				}
				return os.ReadDir(path)
			}
			f.checkRefused(t, dir, filepath.Join(dir, file), want)
			if !failed {
				t.Fatal("inventory was not checked")
			}
		})
	}
}

// 02 §2: keep the list backup if the live XML breaks before or during uninstall.
func TestUninstallKeepsReadableList(t *testing.T) {
	t.Run("preview", func(t *testing.T) {
		f := uninstallFixture(t)
		f.WriteFile(f.ModsConfig, "<ModsConfigData>")
		p, err := f.App.PlanUninstall(app.UninstallOptions{})
		if err != nil || p.Blocked() == nil || !strings.Contains(p.Problem, "restore") {
			t.Errorf("restore not offered: %v %v", p.Problem, err)
		}
		f.checkRefused(t, f.ModsConfig, f.ModsConfig+".rimarcho.bak", f.bak)
	})
	t.Run("cleanup", func(t *testing.T) {
		f := uninstallFixture(t)
		f.WriteFile(f.ModsConfig, "<ModsConfigData><activeMods/></ModsConfigData>")
		p, err := f.App.Uninstall(app.UninstallOptions{}, func(pr app.UninstallProgress) {
			if pr.Item == f.ModsConfig {
				f.WriteFile(f.ModsConfig, "<ModsConfigData>")
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if p.Step(app.UnModsConfig).Items[0].Err == "" || f.after != nil {
			t.Error("cleanup reported success")
		}
		if readFile(t, f.ModsConfig+".rimarcho.bak") != f.bak {
			t.Error("backup changed")
		}
	})
	t.Run("restore", func(t *testing.T) {
		f := uninstallFixture(t)
		f.WriteFile(f.ModsConfig, "<ModsConfigData>")
		f.run(t, app.UninstallOptions{RestoreBackup: true})
		if f.ReadModsConfig() != f.bak {
			t.Error("restore did not replace broken XML")
		}
	})
}

// 02 §2: a build suffix does not make a pack's user data disposable.
func TestUninstallKeepsPackNamedLikeBuild(t *testing.T) {
	f := uninstallFixture(t)
	dir := filepath.Join(f.App.PacksDir(), "Colony"+app.TmpSuffix)
	save := filepath.Join(dir, "userdata", "Saves", "one.rws")
	f.WriteFile(save, "colony")
	if err := f.App.RemoveUnfinished("Colony"); err == nil {
		t.Error("removed pack as staging")
	}
	f.checkRefused(t, dir, save, "colony")
}

// 02 §2: an empty folder among the packs, or one in a packs folder uninstall does not
// delete, does not stop the uninstall.
func TestUninstallPassesHarmlessPackFolders(t *testing.T) {
	f := uninstallFixture(t)
	if err := os.MkdirAll(filepath.Join(f.App.PacksDir(), "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	if p, err := f.App.PlanUninstall(app.UninstallOptions{}); err != nil || p.Problem != "" {
		t.Errorf("an empty folder: %v, problem %q", err, p.Problem)
	}
	out := t.TempDir()
	f.WriteFile(filepath.Join(out, "Colony", "pack.json"), "{")
	f.MustRun("config", "set", "pack.dir", out)
	if p, err := f.App.PlanUninstall(app.UninstallOptions{}); err != nil || p.Problem != "" {
		t.Errorf("a packs folder elsewhere: %v, problem %q", err, p.Problem)
	}
}

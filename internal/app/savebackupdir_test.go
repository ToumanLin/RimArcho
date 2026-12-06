package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// saveBackupsRow is the save backups' managed directory.
func saveBackupsRow(t *testing.T, e *testkit.Env) app.ManagedDirectory {
	t.Helper()
	ds, err := e.App.ManagedDirectories()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.ID == app.SaveBackupsID {
			return d
		}
	}
	t.Fatalf("no %s row: %+v", app.SaveBackupsID, ds)
	return app.ManagedDirectory{}
}

// dirsIn lists root's folders and what each holds, as backupDirs does for the default.
func dirsIn(root string) map[string][]string {
	out := map[string][]string{}
	ents, _ := os.ReadDir(root)
	for _, de := range ents {
		inner, _ := os.ReadDir(filepath.Join(root, de.Name()))
		var names []string
		for _, f := range inner {
			names = append(names, f.Name())
		}
		out[de.Name()] = names
	}
	return out
}

// 12 §4.4, 16 §2.14 (GitHub #53): the save backups folder is a managed directory. It moves
// on the same volume (rename) and across volumes (checked copy, original recycled) with
// every backup in it; Back up, the automatic copy and its rotation follow it; a folder in
// the data directory other than the default is refused, and one chosen there takes it back.
func TestSaveBackupsDirectory(t *testing.T) {
	t.Parallel()
	e, saves := launchCopyEnv(t)
	def := filepath.Join(e.Home, "backups", "saves")
	if d := saveBackupsRow(t, e); env.PathKey(d.Path) != env.PathKey(def) || d.Status != "unused" {
		t.Fatalf("before any backup: %+v", d)
	}
	manual := filepath.Join(def, "20000101-000000")
	e.WriteFile(filepath.Join(manual, "A.rws"), "manual")
	launchOnce(t, e)
	if d := saveBackupsRow(t, e); d.Status != "ok" {
		t.Fatalf("after a backup: %+v", d)
	}
	e.App.GameProbe = func(string) *app.GameRun { return nil }

	// The folder itself, or the data directory: nothing to move.
	if _, err := e.App.MoveDirectory(app.SaveBackupsID, def); !errors.Is(err, app.ErrMoveInPlace) {
		t.Fatalf("move in place: %v", err)
	}
	if got, _ := e.App.DirectoryMoveTarget(app.SaveBackupsID, e.Home); env.PathKey(got) != env.PathKey(def) {
		t.Fatalf("target in the data directory: %s", got)
	}
	// The CLI agrees with the window: the data directory leaves them at their default place
	// (VM 2026-12-06 V3 bug 6).
	if out := e.MustRun("folder", "move", app.SaveBackupsID, e.Home); !strings.Contains(out, "nothing moved") {
		t.Fatalf("folder move into the data directory: %s", out)
	}
	// Anywhere else in the data directory is refused.
	if _, err := e.App.MoveDirectory(app.SaveBackupsID, filepath.Join(e.Home, "elsewhere")); err == nil || !strings.Contains(err.Error(), "data directory") {
		t.Fatalf("a move into the data directory: %v", err)
	}

	// Same volume: a rename, through the CLI.
	away := t.TempDir()
	e.WriteFile(filepath.Join(away, "other.txt"), "a folder in use: the backups go inside it")
	target, err := e.App.DirectoryMoveTarget(app.SaveBackupsID, away)
	if err != nil || target != filepath.Join(away, "RimArcho save backups") {
		t.Fatalf("target: %s %v", target, err)
	}
	e.App.SameVolume = func(string, string) bool { return true }
	e.App.TrashFunc = func(p string) error { t.Fatal("recycled on a rename", p); return nil }
	if out := e.MustRun("folder", "move", app.SaveBackupsID, target); !strings.Contains(out, "renamed") {
		t.Fatalf("folder move: %s", out)
	}
	if _, err := os.Stat(def); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the old folder stayed: %v", err)
	}
	if got := strings.TrimSpace(e.MustRun("config", "get", "saves.backup_dir")); !strings.Contains(got, target) {
		t.Fatalf("config get: %q", got)
	}
	if d := saveBackupsRow(t, e); env.PathKey(d.Path) != env.PathKey(target) || d.Status != "ok" {
		t.Fatalf("after the move: %+v", d)
	}
	moved := dirsIn(target)
	if got := strings.Join(moved["20000101-000000"], ","); got != "A.rws" || autoCopies(moved) != 1 {
		t.Fatalf("moved backups: %v", moved)
	}

	// Launch copies and their rotation in the new folder; the player's backup stays.
	for i := 0; i < app.LaunchCopyKeep+2; i++ {
		touch(t, filepath.Join(saves, "B.rws"), e.Now())
		launchOnce(t, e)
	}
	moved = dirsIn(target)
	if n := autoCopies(moved); n != app.LaunchCopyKeep {
		t.Fatalf("%d automatic copies in the moved folder, want %d: %v", n, app.LaunchCopyKeep, moved)
	}
	if _, ok := moved["20000101-000000"]; !ok {
		t.Fatal("the player's backup was deleted")
	}
	if _, err := os.Stat(def); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a launch wrote to the old folder")
	}
	// Back up writes there too.
	e.MustRun("saves", "backup", "A", "--yes")
	n := 0
	for name, files := range dirsIn(target) {
		if name != "20000101-000000" && strings.Join(files, ",") == "A.rws" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("Back up did not land in the moved folder: %v", dirsIn(target))
	}

	// Uninstall keeps a folder moved out of RimArcho's folders where it is.
	p, err := e.App.PlanUninstall(app.UninstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	kept := false
	for _, s := range p.Steps {
		for _, it := range s.Items {
			if s.Key == app.UnSaves && env.PathKey(it.Path) == env.PathKey(target) {
				kept = it.Do == app.DoKeep
			}
		}
	}
	if !kept {
		t.Fatal("uninstall does not keep the moved save backups where they are")
	}

	// Another volume: a checked copy, then the original to the recycle bin.
	other := filepath.Join(t.TempDir(), "bk")
	e.App.SameVolume = func(string, string) bool { return false }
	var trashed []string
	e.App.TrashFunc = func(p string) error { trashed = append(trashed, p); return os.RemoveAll(p) }
	copied, err := e.App.MoveDirectory(app.SaveBackupsID, other)
	if err != nil || !copied {
		t.Fatalf("move across volumes: copied %v, %v", copied, err)
	}
	if len(trashed) != 1 || env.PathKey(trashed[0]) != env.PathKey(target) {
		t.Fatalf("recycled %v, want the old folder", trashed)
	}
	if got := dirsIn(other); autoCopies(got) != app.LaunchCopyKeep || len(got["20000101-000000"]) != 1 {
		t.Fatalf("copied backups: %v", got)
	}
	if b, err := os.ReadFile(filepath.Join(other, "20000101-000000", "A.rws")); err != nil || string(b) != "manual" {
		t.Fatalf("the player's backup: %q %v", b, err)
	}

	// Back to the default, by choosing the data directory: the setting is cleared.
	back, err := e.App.DirectoryMoveTarget(app.SaveBackupsID, e.Home)
	if err != nil || env.PathKey(back) != env.PathKey(def) {
		t.Fatalf("target back: %s %v", back, err)
	}
	if _, err := e.App.MoveDirectory(app.SaveBackupsID, back); err != nil {
		t.Fatal(err)
	}
	if v := e.App.Store.Meta("cfg:saves.backup_dir"); v != "" {
		t.Fatalf("saves.backup_dir after moving back: %q", v)
	}
	if got := dirsIn(def); autoCopies(got) != app.LaunchCopyKeep {
		t.Fatalf("back home: %v", got)
	}
}

// 12 §4.4: a moved save backups folder that is unavailable (its drive unplugged) is never
// recreated: the launch goes on without a copy and records the failure, Back up refuses,
// and the Folders row says the folder is unavailable.
func TestLaunchCopyMovedFolderUnavailable(t *testing.T) {
	t.Parallel()
	e, saves := launchCopyEnv(t)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	away := filepath.Join(t.TempDir(), "drive", "RimArcho save backups")
	if err := os.MkdirAll(filepath.Dir(away), 0o755); err != nil {
		t.Fatal(err)
	}
	// Not used yet: the move creates the folder at the new place and records it.
	if _, err := e.App.MoveDirectory(app.SaveBackupsID, away); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(away); err != nil || !st.IsDir() {
		t.Fatalf("the new folder: %v", err)
	}
	// The drive goes away.
	if err := os.RemoveAll(filepath.Dir(away)); err != nil {
		t.Fatal(err)
	}
	if d := saveBackupsRow(t, e); d.Status != "missing" {
		t.Fatalf("an unavailable folder's row: %+v", d)
	}
	touch(t, filepath.Join(saves, "B.rws"), e.Now())
	launchOnce(t, e)
	failed := false
	rows, _ := e.App.Operations(oplog.Query{})
	for _, r := range rows {
		if r.Op == oplog.SaveBackup && r.Result == oplog.Failed && strings.Contains(r.Detail, "unavailable") {
			failed = true
		}
		if r.Op == oplog.Launch && r.Result != oplog.OK {
			t.Fatalf("launch row: %+v", r)
		}
	}
	if !failed {
		t.Fatalf("no failed save.backup row naming the folder: %+v", rows)
	}
	if out, code := e.Run("saves", "backup", "A", "--yes"); code == 0 || !strings.Contains(out, "unavailable") {
		t.Fatalf("Back up to an unavailable folder: %d %s", code, out)
	}
	if _, err := os.Stat(filepath.Dir(away)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the unavailable folder was recreated")
	}
	if _, err := os.Stat(filepath.Join(e.Home, "backups", "saves")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the copy fell back to the default folder")
	}
}

package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// localMoveEnv: a home whose local folder holds the lock library with a pinned Mod linked
// from the game's Mods/ and the save backups moved into it, and whose packs folder the
// player moved elsewhere. It returns the locked Mod's ID, its link and the packs folder.
func localMoveEnv(t *testing.T) (e *testkit.Env, id, link, packs string) {
	t.Helper()
	e = testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("tester.localroot", "Local Root"))
	e.AddEnv(false)
	scanNow(t, e)
	e.MustRun("enable", "ws:5100")
	e.MustRun("pin", "ws:5100")
	e.MustRun("save")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range st.Ix.Mods {
		if m.SourceLabel == app.LockLabel {
			id = m.ID
		}
	}
	if id == "" {
		t.Fatal("no locked copy")
	}
	link = filepath.Join(e.Game, "Mods", app.DeployName(st.Ix.ByID[id]))
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	e.App.SameVolume = func(string, string) bool { return true }
	packs = filepath.Join(e.Root, "PacksElsewhere")
	e.MustRun("folder", "move", "packs", packs)
	e.MustRun("folder", "move", app.SaveBackupsID, e.App.LocalDir())
	return e, id, link, packs
}

// `folder move local <dir>` (Settings › Folders, the local folder's heading) moves RimArcho's
// local folder with everything in it in one step (17 §3): every folder inside it ends at the
// same place inside the new one with its settings and records changed (the lock library, its
// source, the save backups set into it), RimArcho's links in the games' Mods/ point into the
// new place, the locked Mod keeps its ID, and a folder the player had moved elsewhere (packs)
// stays where it is. Same drive: a rename; another drive: a checked copy, the original in the
// recycle bin. A folder that exists is read as "move to…" reads it: RimArcho inside it.
func TestMoveLocalRoot(t *testing.T) {
	t.Parallel()
	for _, cross := range []bool{false, true} {
		t.Run(map[bool]string{false: "rename", true: "copy"}[cross], func(t *testing.T) {
			t.Parallel()
			e, id, link, packs := localMoveEnv(t)
			old := e.App.LocalDir()
			oldBackups := e.App.SaveBackupDir()
			if !source.Within(oldBackups, old) || !source.Within(e.App.LockDir(), old) {
				t.Fatalf("setup: backups %s, locks %s, local %s", oldBackups, e.App.LockDir(), old)
			}
			e.App.SameVolume = func(string, string) bool { return !cross }
			var trashed []string
			e.App.TrashFunc = func(p string) error { trashed = append(trashed, p); return os.RemoveAll(p) }
			moves, stay, err := e.App.LocalMoveFolders()
			if err != nil || !hasDir(moves, "lock") || !hasDir(moves, app.SaveBackupsID) || !hasDir(stay, "packs") || hasDir(moves, "packs") {
				t.Fatalf("moves %v, stay %v, %v", dirIDs(moves), dirIDs(stay), err)
			}

			dest := filepath.Join(e.Root, "OtherDrive")
			e.WriteFile(filepath.Join(dest, "keep.txt"), "a folder in use: RimArcho goes inside it")
			if out := e.MustRun("folder", "move", app.LocalRootID, dest, "--dry-run"); !strings.Contains(out, "preview") {
				t.Fatalf("dry run: %s", out)
			}
			if e.App.LocalDir() != old {
				t.Fatal("the dry run moved")
			}
			out := e.MustRun("folder", "move", app.LocalRootID, dest)
			target := filepath.Join(dest, "RimArcho")
			if !strings.Contains(out, target) || strings.Contains(out, "renamed") == cross {
				t.Fatalf("folder move local: %s", out)
			}
			if env.PathKey(e.App.LocalDir()) != env.PathKey(target) {
				t.Fatalf("local.dir %s, want %s", e.App.LocalDir(), target)
			}
			if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("the old folder stayed: %v", err)
			}
			if cross && (len(trashed) != 1 || env.PathKey(trashed[0]) != env.PathKey(old)) {
				t.Fatalf("recycle bin got %v, want %s", trashed, old)
			} else if !cross && len(trashed) != 0 {
				t.Fatalf("recycled on a rename: %v", trashed)
			}
			for _, c := range [][2]string{{e.App.LockDir(), filepath.Join(target, "locked")}, {e.App.SaveBackupDir(), filepath.Join(target, filepath.Base(oldBackups))}, {e.App.PacksDir(), packs}} {
				if env.PathKey(c[0]) != env.PathKey(c[1]) {
					t.Fatalf("folder at %s, want %s", c[0], c[1])
				}
			}
			if got := e.App.Store.Meta("directory.used:lock"); got != "" && !source.Within(got, target) {
				t.Fatalf("directory.used:lock still %s", got)
			}
			ss, _ := e.App.Store.AllSources()
			for _, s := range ss {
				if s.Status != source.StatusRetired && source.Within(s.Root, old) {
					t.Fatalf("source %s still at %s", s.Label, s.Root)
				}
			}
			realTarget, _ := source.RealPath(target)
			if actual, err := source.RealPath(link); err != nil || !source.Within(actual, realTarget) {
				t.Fatalf("deployment link after the move: %s %v", actual, err)
			}
			for _, d := range mustDirs(t, e.App) {
				if d.Status != "ok" && d.Status != "unused" {
					t.Fatalf("after the move: %+v", d)
				}
			}
			scanNow(t, e)
			st, err := e.App.Loadout()
			if err != nil || st.Ix.ByID[id] == nil || st.Ix.ByID[id].Status != identity.Live || st.List.Index(id) < 0 {
				t.Fatalf("the locked Mod after the move: %v", err)
			}
			// the new place itself: nothing to move
			if out := e.MustRun("folder", "move", app.LocalRootID, target); !strings.Contains(out, "nothing moved") {
				t.Fatalf("move in place: %s", out)
			}
		})
	}
}

// What a move of the local folder refuses before anything is written, as a folder's move
// does (03 §4.2): a running game, a place inside it, in the data directory or in a game
// folder, an occupied folder. Records that cannot be written put the folder back, with
// RimArcho's links, and leave local.dir as it was.
func TestMoveLocalRootRefusals(t *testing.T) {
	t.Parallel()
	e, _, link, _ := localMoveEnv(t)
	old := e.App.LocalDir()
	e.App.TrashFunc = func(p string) error { t.Fatal("recycled", p); return nil }
	busy := filepath.Join(e.Root, "Busy")
	e.WriteFile(filepath.Join(busy, "x.txt"), "x")
	for _, c := range []struct{ to, want string }{
		{filepath.Join(old, "inner"), "inside the folder"},
		{filepath.Join(e.Home, "local"), "data directory"},
		{filepath.Join(e.Game, "RimArcho"), "overlaps"},
		{busy, "occupied"},
	} {
		if _, err := e.App.MoveDirectory(app.LocalRootID, c.to); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("move to %s: %v, want %q", c.to, err, c.want)
		}
	}
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42} }
	if _, err := e.App.MoveDirectory(app.LocalRootID, filepath.Join(e.Root, "Moved")); err == nil || !strings.Contains(err.Error(), "running") {
		t.Fatalf("a running game: %v", err)
	}
	e.App.GameProbe = func(string) *app.GameRun { return nil }

	for _, cross := range []bool{false, true} {
		e.App.SameVolume = func(string, string) bool { return !cross }
		if _, err := e.App.Store.DB.Exec(`CREATE TRIGGER fail_move BEFORE UPDATE OF root ON source BEGIN SELECT RAISE(ABORT, 'injected'); END`); err != nil {
			t.Fatal(err)
		}
		to := filepath.Join(e.Root, "Moved")
		if _, err := e.App.MoveDirectory(app.LocalRootID, to); err == nil || !strings.Contains(err.Error(), "stays at") {
			t.Fatalf("cross %v: %v", cross, err)
		}
		e.App.Store.DB.Exec(`DROP TRIGGER fail_move`)
		if _, err := os.Stat(to); !os.IsNotExist(err) {
			t.Fatal("folder left at the new place", err)
		}
		if e.App.LocalDir() != old || e.App.Store.Meta("cfg:local.dir") != "" {
			t.Fatalf("local.dir changed: %s", e.App.LocalDir())
		}
		realOld, _ := source.RealPath(old)
		if actual, err := source.RealPath(link); err != nil || !source.Within(actual, realOld) {
			t.Fatalf("deployment link not back: %s %v", actual, err)
		}
		rows, _ := e.App.Store.ManagedLinks()
		for _, r := range rows {
			if !store.LinkFinished(r.Phase) {
				t.Fatalf("ledger left %s in %q", r.Name, r.Phase)
			}
		}
	}
}

// TestRule17LocalMoveKeepsDownloadFoldersWhereItSaid: the download folders not chosen yet
// (subscriptions, SteamCMD downloads) end where the move's preview put them: "moves with
// it" inside the new folder, "stays" where they were, also when the drives of the game and
// the local folder then match or differ otherwise (17 §3; 1.1.11 VM round V3, Bug 3: they
// went to C:\RimArcho against the preview).
func TestRule17LocalMoveKeepsDownloadFoldersWhereItSaid(t *testing.T) {
	t.Parallel()
	for _, c := range []string{"game drive", "other drive"} {
		t.Run(c, func(t *testing.T) {
			t.Parallel()
			e, _, _, _ := localMoveEnv(t)
			old := e.App.LocalDir()
			dest := filepath.Join(e.Root, "Dest")
			if err := os.MkdirAll(dest, 0o755); err != nil {
				t.Fatal(err)
			}
			// "game drive": the local folder starts on the game's drive and moves to another
			// one; "other drive": it starts apart from the game and moves onto its drive.
			apart := dest
			if c == "other drive" {
				apart = old
			}
			vol := func(p string) bool { return source.Within(p, apart) }
			e.App.SameVolume = func(x, y string) bool { return vol(x) == vol(y) }
			e.App.VolumeRoot = func(string) string { return filepath.Join(e.Root, "GameDrive") }
			e.App.TrashFunc = os.RemoveAll

			moves, stay, err := e.App.LocalMoveFolders()
			if err != nil {
				t.Fatal(err)
			}
			before := map[string]string{app.SubscribedLabel: e.App.SubscribedDir(), app.SteamCMDModsID: e.App.SteamCMDModsDir()}
			e.MustRun("folder", "move", app.LocalRootID, dest)
			target := e.App.LocalDir()
			after := map[string]string{app.SubscribedLabel: e.App.SubscribedDir(), app.SteamCMDModsID: e.App.SteamCMDModsDir()}
			for id, p := range before {
				want := p
				switch {
				case hasDir(moves, id):
					want = filepath.Join(target, strings.TrimPrefix(p, old))
				case !hasDir(stay, id):
					t.Fatalf("%s neither moves nor stays: moves %v, stay %v", id, dirIDs(moves), dirIDs(stay))
				}
				if env.PathKey(after[id]) != env.PathKey(want) {
					t.Errorf("%s: %s after the move, the preview said %s", id, after[id], want)
				}
			}
			if c == "game drive" && (!hasDir(moves, app.SubscribedLabel) || !hasDir(moves, app.SteamCMDModsID)) {
				t.Errorf("on the game's drive the download folders are inside the local folder: moves %v", dirIDs(moves))
			}
		})
	}
}

func mustDirs(t *testing.T, a *app.App) []app.ManagedDirectory {
	t.Helper()
	ds, err := a.ManagedDirectories()
	if err != nil {
		t.Fatal(err)
	}
	return ds
}

func hasDir(ds []app.ManagedDirectory, id string) bool {
	for _, d := range ds {
		if d.ID == id {
			return true
		}
	}
	return false
}

func dirIDs(ds []app.ManagedDirectory) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.ID)
	}
	return out
}

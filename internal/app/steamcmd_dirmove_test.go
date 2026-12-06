package app_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A player's report (2026-12-03): moving or locating the SteamCMD download folder in
// Settings "did nothing, not even after a restart"; `config set steamcmd-mods.dir` did. In
// 1.1.7 the folders page had no row for the download folder: its only SteamCMD row was the
// downloaded Mods' source, and moving it left `steamcmd-mods.dir` behind, so the next
// download made the old folder again. Since 1.1.8 the row is the folder itself (16 §2.14).
// Each way the page changes it (move on one drive, move to another, locate after moving
// it by hand), in a home that stored the folder and in one from 1.1.7 that never did, must
// hold after a restart and take the next download.
func TestSteamCMDDownloadsMoveAndLocate(t *testing.T) {
	for _, upgraded := range []bool{false, true} {
		for _, how := range []string{"move", "move-other-drive", "locate"} {
			t.Run(fmt.Sprintf("%s upgraded=%v", how, upgraded), func(t *testing.T) {
				t.Parallel()
				e := setup(t, false)
				e.App.GameProbe = func(string) *app.GameRun { return nil }
				stubDownloadSteamCMD(t, e)
				if _, err := e.App.SubscribeWorkshop([]string{"8100"}, true, false); err != nil {
					t.Fatal(err)
				}
				if upgraded {
					// 1.1.7 never stored the folder: it was always the one under the local folder.
					if err := e.App.Store.SetMeta("cfg:steamcmd-mods.dir", ""); err != nil {
						t.Fatal(err)
					}
				}
				drives := func() {
					if how == "move-other-drive" {
						gameDrives(e, "DriveD")
					}
				}
				drives()
				old := e.App.SteamCMDModsDir()
				parent := filepath.Join(e.Root, "DriveD", "Games")
				e.MkdirAll(parent)
				e.WriteFile(filepath.Join(parent, "other.txt"), "not empty")
				to, err := e.App.DirectoryMoveTarget(app.SteamCMDModsID, parent)
				if err != nil || to != filepath.Join(parent, "steamcmd-mods") {
					t.Fatalf("target: %s %v", to, err)
				}
				if how == "locate" {
					e.Move(old, to)
					e.MustRun("folder", "set", app.SteamCMDModsID, to)
				} else {
					e.MustRun("folder", "move", app.SteamCMDModsID, to)
				}
				check := func(when string) {
					t.Helper()
					if d := directory(t, e.App, app.SteamCMDModsID); e.App.SteamCMDModsDir() != to || d.Path != to || d.Status != "ok" {
						t.Fatalf("%s: folder %s, row %+v; want %s", when, e.App.SteamCMDModsDir(), d, to)
					}
					ds, err := e.App.ManagedDirectories()
					if err != nil {
						t.Fatal(err)
					}
					for _, d := range ds {
						if d.Kind == "steamcmd" {
							t.Fatalf("%s: the downloads have a row of their own: %+v", when, d)
						}
					}
				}
				check("moved")
				e.Open()
				e.App.GameProbe = func(string) *app.GameRun { return nil }
				stubDownloadSteamCMD(t, e)
				drives()
				check("after a restart")
				if _, err := e.App.SubscribeWorkshop([]string{"8200"}, true, false); err != nil {
					t.Fatal(err)
				}
				content := filepath.Join(to, "steamapps", "workshop", "content", "294100")
				for _, id := range []string{"8100", "8200"} {
					if _, err := os.Stat(filepath.Join(content, id)); err != nil {
						t.Fatalf("item %s: %v", id, err)
					}
				}
				if _, err := os.Lstat(old); !os.IsNotExist(err) {
					t.Fatalf("the next download made the old folder again: %v", err)
				}
				check("after the next download")
			})
		}
	}
}

// "move to…" asks where the folder goes. An empty folder the player chose (made for it) is
// the destination itself; any other folder gets it inside under its own name, and a drive's
// root never becomes it (16 §2.14). The move replaces the empty folder, also across drives
// and for a folder not used yet; a folder with something in it is still refused.
func TestMoveIntoEmptyFolder(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.App.SteamCMDNoPath = true
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	own := filepath.Join(e.App.LocalDir(), "steamcmd")
	e.WriteFile(filepath.Join(own, deps.SteamCMDExecutable()), "stub marker")
	empty := filepath.Join(e.Root, "Tools", "SteamCMD")
	e.MkdirAll(empty)
	full := filepath.Join(e.Root, "Tools")
	root := filepath.VolumeName(e.Root) + string(filepath.Separator)
	for _, c := range []struct{ chosen, want string }{
		{empty, empty},
		{full, filepath.Join(full, "steamcmd")},
		{root, filepath.Join(root, "steamcmd")},
	} {
		if got, err := e.App.DirectoryMoveTarget("steamcmd-tool", c.chosen); err != nil || got != c.want {
			t.Fatalf("target for %s: %s %v; want %s", c.chosen, got, err, c.want)
		}
	}
	if _, err := e.App.PlanDirectoryMove("steamcmd-tool", empty); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.MoveDirectory("steamcmd-tool", full); err == nil {
		t.Fatal("moved onto a folder with something in it")
	}
	if _, err := e.App.MoveDirectory("steamcmd-tool", empty); err != nil {
		t.Fatal(err)
	}
	if i := e.App.Deps().Status(deps.SteamCMD); !i.Own || i.Dir != empty {
		t.Fatalf("moved into the empty folder: %+v", i)
	}
	if _, err := os.Stat(filepath.Join(empty, "steamcmd")); !os.IsNotExist(err) {
		t.Fatal("a steamcmd folder was made inside the chosen one")
	}
	// Across drives (copied), and a download folder not used yet.
	gameDrives(e, "Other")
	other := filepath.Join(e.Root, "Other", "SteamCMD")
	e.MkdirAll(other)
	if copied, err := e.App.MoveDirectory("steamcmd-tool", other); err != nil || !copied {
		t.Fatalf("across drives: %v %v", copied, err)
	}
	if e.App.SteamCMDDir() != other {
		t.Fatalf("SteamCMD at %s", e.App.SteamCMDDir())
	}
	downloads := filepath.Join(e.Root, "Other", "Downloads")
	e.MkdirAll(downloads)
	if to, err := e.App.DirectoryMoveTarget(app.SteamCMDModsID, downloads); err != nil || to != downloads {
		t.Fatalf("download target: %s %v", to, err)
	}
	if _, err := e.App.MoveDirectory(app.SteamCMDModsID, downloads); err != nil {
		t.Fatal(err)
	}
	if e.App.SteamCMDModsDir() != downloads {
		t.Fatalf("downloads at %s", e.App.SteamCMDModsDir())
	}
	// Back home: RimArcho's local folder, empty now, holds the places of its other folders,
	// so SteamCMD goes inside it, under its default name though its folder is "SteamCMD".
	local := e.App.LocalDir()
	if ents, err := os.ReadDir(local); err != nil || len(ents) != 0 {
		t.Fatalf("local folder not empty: %v %v", ents, err)
	}
	if to, err := e.App.DirectoryMoveTarget("steamcmd-tool", local); err != nil || to != own {
		t.Fatalf("target in the local folder: %s %v", to, err)
	} // An empty folder that is a mount point (a drive mounted there) gets the folder inside it.
	e.MkdirAll(filepath.Join(e.Root, "Mounted", "Other"))
	if to, err := e.App.DirectoryMoveTarget(app.SteamCMDModsID, filepath.Join(e.Root, "Mounted", "Other")); err != nil || to != filepath.Join(e.Root, "Mounted", "Other", "steamcmd-mods") {
		t.Fatalf("target on a mount point: %s %v", to, err)
	}
}

// A SteamCMD the player chose by hand stays external when the folders page moves it into
// RimArcho's default SteamCMD folder (17 §2.1): uninstall and "remove" leave it alone.
func TestHandSetSteamCMDMovedIntoDefaultStaysExternal(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.App.SteamCMDNoPath = true
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	tools := filepath.Join(e.Root, "Tools", "steamcmd")
	exe := filepath.Join(tools, deps.SteamCMDExecutable())
	e.WriteFile(exe, "stub marker")
	e.MustRun("config", "set", "steamcmd.path", exe)
	own := filepath.Join(e.App.LocalDir(), "steamcmd")
	e.MkdirAll(filepath.Dir(own))
	e.MustRun("folder", "move", "steamcmd-tool", own)
	if p := e.App.Store.Meta("cfg:steamcmd.path"); p != filepath.Join(own, deps.SteamCMDExecutable()) {
		t.Fatalf("path %q", p)
	}
	if i := e.App.Deps().Status(deps.SteamCMD); i.Own || i.Source != "config" {
		t.Fatalf("a hand-set SteamCMD became RimArcho's own: %+v", i)
	}
}

// Moving RimArcho's own SteamCMD back to its default folder, or locating it there, leaves it
// as it was before anything moved: no steamcmd.path and no moved-folder record (17 §2.1).
func TestSteamCMDBackInDefaultFolder(t *testing.T) {
	t.Parallel()
	for _, back := range []string{"move", "set"} {
		e := testkit.New(t)
		e.App.SteamCMDNoPath = true
		e.App.GameProbe = func(string) *app.GameRun { return nil }
		own := filepath.Join(e.App.LocalDir(), "steamcmd")
		e.WriteFile(filepath.Join(own, deps.SteamCMDExecutable()), "stub marker")
		moved := filepath.Join(e.Root, "Tools", "steamcmd")
		e.MkdirAll(filepath.Dir(moved))
		e.MustRun("folder", "move", "steamcmd-tool", moved)
		if e.App.Store.Meta("cfg:steamcmd.path") == "" {
			t.Fatal("the move wrote no path")
		}
		if back == "move" {
			e.MustRun("folder", "move", "steamcmd-tool", own)
		} else {
			e.Move(moved, own)
			e.MustRun("folder", "set", "steamcmd-tool", own)
		}
		if p, m := e.App.Store.Meta("cfg:steamcmd.path"), e.App.Store.Meta("directory.own:steamcmd-tool"); p != "" || m != "" {
			t.Fatalf("%s back: path %q, record %q", back, p, m)
		}
		if i := e.App.Deps().Status(deps.SteamCMD); !i.Own || i.Source != "own" || i.Dir != own {
			t.Fatalf("%s back: %+v", back, i)
		}
		if d := directory(t, e.App, "steamcmd-tool"); d.Path != own || d.Status != "ok" {
			t.Fatalf("%s back: row %+v", back, d)
		}
	}
}

// 16 §2.14 (VM 2026-12-03 V3 bug 9): "move to…" given the folder itself, or the folder that
// already holds it, moves nothing and says so, instead of "source is a link or old and new
// directories overlap".
func TestMoveToWhereItIs(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.App.SteamCMDNoPath = true
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	own := filepath.Join(e.App.LocalDir(), "steamcmd")
	e.WriteFile(filepath.Join(own, deps.SteamCMDExecutable()), "stub marker")
	for _, chosen := range []string{own, e.App.LocalDir()} {
		if got, err := e.App.DirectoryMoveTarget("steamcmd-tool", chosen); err != nil || got != own {
			t.Fatalf("target for %s: %s %v; want %s", chosen, got, err, own)
		}
	}
	if _, err := e.App.PlanDirectoryMove("steamcmd-tool", own); !errors.Is(err, app.ErrMoveInPlace) {
		t.Fatalf("plan: %v", err)
	}
	if _, err := e.App.MoveDirectory("steamcmd-tool", own); !errors.Is(err, app.ErrMoveInPlace) {
		t.Fatalf("move: %v", err)
	}
	// The CLI reads a folder that exists as "move to…" does: the folder holding it too
	// (VM 2026-12-06 V3 bug 5).
	for _, chosen := range []string{own, e.App.LocalDir()} {
		if out := e.MustRun("folder", "move", "steamcmd-tool", chosen); !strings.Contains(out, "nothing moved") {
			t.Fatalf("folder move %s:\n%s", chosen, out)
		}
	}
}

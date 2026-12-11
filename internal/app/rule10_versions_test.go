package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// oldModsEnv is a RimWorld 1.7 Game Config whose list holds two Mods that list only 1.6
// and older (one with 1.5 and 1.6 folders, one with a LoadFolders.xml for 1.6 only) and one
// that lists 1.7 and carries a 1.6 folder besides its 1.7 one.
func oldModsEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := setup(t, true)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5033 rev1153\n")
	old := testkit.Sample("tester.old", "Old16")
	old.Supported = []string{"1.5", "1.6"}
	old.Files["1.5/Defs/x.xml"] = "<Defs/>"
	old.Files["1.6/Defs/x.xml"] = "<Defs/>"
	e.AddWorkshop("2001", old)
	lf := testkit.Sample("tester.lf", "LF16")
	lf.Supported = []string{"1.6"}
	lf.Files["LoadFolders.xml"] = "<loadFolders><v1.6><li>/</li><li>1.6</li></v1.6></loadFolders>"
	lf.Files["1.6/Defs/y.xml"] = "<Defs/>"
	e.AddWorkshop("2003", lf)
	both := testkit.Sample("tester.new", "New17")
	both.Supported = []string{"1.6", "1.7"}
	both.Files["1.6/Defs/z.xml"] = "<Defs/>"
	both.Files["1.7/Defs/z.xml"] = "<Defs/>"
	e.AddWorkshop("2002", both)
	e.WriteModsConfig("1.7.5033 rev1153", "ludeon.rimworld", "tester.old", "tester.lf", "tester.new")
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	return e
}

func packEntry(p *app.Pack, pkg string) *app.PackEntry {
	for i := range p.Entries {
		if p.Entries[i].PackageID == pkg {
			return &p.Entries[i]
		}
	}
	return nil
}

// 10 §2, 05 §4.5, 16 §2.6: a Mod that does not list the game's version is never left out
// of a pack. On a 1.7 game a pack keeps the Mods that list only 1.6: the build names them
// as a warning that says they stay in the pack, the pack carries them, and its launch
// writes them into the pack's ModsConfig.xml. Only the player removes a Mod.
func TestRule10PackKeepsModsNotListingGame(t *testing.T) {
	t.Parallel()
	e := oldModsEnv(t)
	out := e.MustRun("pack", "build", "old")
	if !strings.Contains(out, "2 mods do not list the game's version: still in the pack, and may still work") ||
		!strings.Contains(out, "Old16 (1.5 1.6)") || !strings.Contains(out, "LF16 (1.6)") {
		t.Fatalf("build:\n%s", out)
	}
	p, err := e.App.ReadPack("old")
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range []string{"tester.old", "tester.lf", "tester.new"} {
		pe := packEntry(p, pkg)
		if pe == nil {
			t.Fatalf("the pack left out %s: %+v", pkg, p.Entries)
		}
		if _, err := os.Stat(filepath.Join(e.App.PacksDir(), "old", "mods", pe.Folder, "About", "About.xml")); err != nil {
			t.Errorf("%s: no copy: %v", pkg, err)
		}
	}
	// what 1.7 loads of a 1.6-only Mod is its 1.6 folder: that one is never trimmed
	if pe := packEntry(p, "tester.old"); strings.Join(pe.TrimmedDir, ",") != "1.5" {
		t.Errorf("Old16 trimmed %v, want 1.5 only", pe.TrimmedDir)
	}
	if pe := packEntry(p, "tester.lf"); len(pe.TrimmedDir) != 0 {
		t.Errorf("LF16 trimmed %v", pe.TrimmedDir)
	}
	e.MustRun("pack", "launch", "old")
	b, err := os.ReadFile(filepath.Join(e.App.PacksDir(), "old", "userdata", "Config", "ModsConfig.xml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range []string{"tester.old", "tester.lf", "tester.new"} {
		if !strings.Contains(string(b), "<li>"+pkg+"</li>") {
			t.Errorf("the pack's ModsConfig.xml has no %s:\n%s", pkg, b)
		}
	}
}

// 10 §2 (the player's will): leaving out other game versions' folders is the player's
// choice. With --keep-versions every Mod is copied whole, its folders for other versions
// too, and the build says so.
func TestRule10PackKeepVersions(t *testing.T) {
	t.Parallel()
	e := oldModsEnv(t)
	dry := e.MustRun("pack", "build", "whole", "--dry-run")
	if !strings.Contains(dry, "--keep-versions keeps these folders") || !strings.Contains(dry, "New17: 1.6") {
		t.Fatalf("default build trims and names the choice:\n%s", dry)
	}
	out := e.MustRun("pack", "build", "whole", "--keep-versions")
	if !strings.Contains(out, "trimmed: nothing (every game version's folders are kept)") {
		t.Fatalf("build:\n%s", out)
	}
	p, err := e.App.ReadPack("whole")
	if err != nil {
		t.Fatal(err)
	}
	if p.Trimmed != 0 {
		t.Errorf("trimmed %d bytes", p.Trimmed)
	}
	for pkg, dir := range map[string]string{"tester.old": "1.5", "tester.new": "1.6"} {
		pe := packEntry(p, pkg)
		if len(pe.TrimmedDir) != 0 {
			t.Errorf("%s trimmed %v", pkg, pe.TrimmedDir)
		}
		if _, err := os.Stat(filepath.Join(e.App.PacksDir(), "whole", "mods", pe.Folder, dir, "Defs")); err != nil {
			t.Errorf("%s: the copy has no %s folder: %v", pkg, dir, err)
		}
	}
}

// 10 §2: without the game's version nothing says which version folders the game loads, so
// a build keeps every one (and warns) instead of keeping only the lowest.
func TestRule10PackUnknownGameKeepsVersions(t *testing.T) {
	t.Parallel()
	e := oldModsEnv(t)
	game, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	game.GameVersion = ""
	if err := e.App.Store.UpdateGame(&store.Game{ID: game.GameID, Name: game.Name, GameRoot: game.GameRoot}); err != nil {
		t.Fatal(err)
	}
	r, err := e.App.BuildPack("unknown", true)
	if err != nil {
		t.Fatal(err)
	}
	if !r.KeepVersions || r.Pack.Trimmed != 0 || len(r.Warnings) == 0 {
		t.Fatalf("keep %v, trimmed %d, warnings %v", r.KeepVersions, r.Pack.Trimmed, r.Warnings)
	}
	for _, pe := range r.Pack.Entries {
		if len(pe.TrimmedDir) != 0 {
			t.Errorf("%s trimmed %v", pe.Name, pe.TrimmedDir)
		}
	}
}

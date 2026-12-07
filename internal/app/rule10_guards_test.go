package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 10 §2 step 4: a build needs the copies' size plus 256 MB free on the pack volume; one
// byte less is refused before anything is written.
func TestRule10BuildNeedsSpaceMargin(t *testing.T) {
	t.Parallel()
	a := readyPackEnv(t)
	dry, err := a.BuildPack("margin", true)
	if err != nil || dry.Need <= 0 {
		t.Fatalf("dry run: %+v %v", dry, err)
	}
	a.FreeSpace = func(string) int64 { return dry.Need + app.SpaceMargin - 1 }
	if _, err := a.BuildPack("margin", false); !errors.Is(err, app.ErrNoSpace) {
		t.Fatalf("one byte short of the margin: %v", err)
	}
	if _, err := os.Stat(filepath.Join(a.PacksDir(), "margin"+app.TmpSuffix)); err == nil {
		t.Fatal("a refused build left its folder")
	}
	a.FreeSpace = func(string) int64 { return dry.Need + app.SpaceMargin }
	if _, err := a.BuildPack("margin", false); err != nil {
		t.Fatalf("exactly the margin: %v", err)
	}
}

// 10 §2 step 3: the copy leaves out the Mod's .git and .rimarcho (its own origin.json is
// written fresh), and a link inside the Mod pointing outside it is skipped, not followed,
// and counted.
func TestRule10BuildCopyLeavesOut(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	mod := filepath.Join(e.Game, "Mods", "Versions")
	e.WriteFile(filepath.Join(mod, ".git", "HEAD"), "ref: refs/heads/main")
	e.WriteFile(filepath.Join(mod, ".rimarcho", "note"), "the Mod's own marker")
	outside := filepath.Join(e.Root, "outside")
	e.WriteFile(filepath.Join(outside, "secret.txt"), "not the Mod's")
	e.Junction(filepath.Join(mod, "Common", "Linked"), outside)
	scanNow(t, e)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("enable", "pkg:tester.versions")
	e.MustRun("save")
	r, err := e.App.BuildPack("leaves", false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Skipped != 1 {
		t.Errorf("skipped links: %d, want 1", r.Skipped)
	}
	var folder string
	for _, pe := range r.Pack.Entries {
		if pe.PackageID == "tester.versions" {
			folder = pe.Folder
		}
	}
	copyDir := filepath.Join(r.Dir, "mods", folder)
	for _, rel := range []string{".git", ".rimarcho/note", "Common/Linked"} {
		if _, err := os.Lstat(filepath.Join(copyDir, filepath.FromSlash(rel))); err == nil {
			t.Errorf("the copy has %s", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(copyDir, ".rimarcho", "origin.json")); err != nil {
		t.Errorf("no origin.json in the copy: %v", err)
	}
}

// 10 §1 "Location": the pack directory is packs in RimArcho's local folder unless pack.dir
// (archo config set pack.dir) names another.
func TestRule10PackDirSetting(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	if got, want := e.App.PacksDir(), filepath.Join(e.App.LocalDir(), "packs"); got != want {
		t.Fatalf("default pack directory %q, want %q", got, want)
	}
	other := filepath.Join(e.Root, "elsewhere", "packs")
	e.MustRun("config", "set", "pack.dir", other)
	if got := e.App.PacksDir(); got != other {
		t.Fatalf("pack.dir set: %q, want %q", got, other)
	}
}

// 10 §2 step 1, §3 steps 1 and 3, §4: a build refuses a name a pack already has; a
// list-only pack directory cannot launch and names archo loadout import; a launch refuses
// while a game runs and when a real folder holds a link's name; export never overwrites.
func TestRule10PackRefusals(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("pack", "build", "first")
	if out, code := e.Run("pack", "build", "first"); code == 0 || !strings.Contains(out, "exists") {
		t.Fatalf("a second build of the name: exit %d\n%s", code, out)
	}
	file := filepath.Join(e.Root, "taken.archopack")
	e.WriteFile(file, "the player's file")
	if _, err := e.App.ExportPack("first", file, false); err == nil {
		t.Fatal("export overwrote a file")
	}
	if b, _ := os.ReadFile(file); string(b) != "the player's file" {
		t.Fatal("export changed the file it refused")
	}
	e.WriteFile(filepath.Join(e.App.PacksDir(), "listonly", "pack.json"), `{"format":2,"name":"listonly","light":true,"entries":[]}`)
	if _, err := e.App.LaunchPack("listonly", true); err == nil || !strings.Contains(err.Error(), "loadout import") {
		t.Fatalf("a list-only pack launched: %v", err)
	}
	p, err := e.App.ReadPack("first")
	if err != nil {
		t.Fatal(err)
	}
	var folder string
	for _, pe := range p.Entries {
		if !pe.Official {
			folder = pe.Folder
		}
	}
	squat := filepath.Join(e.Game, "Mods", "!ArchoPack_first_"+folder)
	e.WriteFile(filepath.Join(squat, "About", "About.xml"), "<ModMetaData/>")
	if _, err := e.App.LaunchPack("first", false); err == nil || !strings.Contains(err.Error(), "not a link") {
		t.Fatalf("a real folder at a link's name: %v", err)
	}
	if err := os.RemoveAll(squat); err != nil {
		t.Fatal(err)
	}
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 7} }
	if _, err := e.App.LaunchPack("first", false); err == nil {
		t.Fatal("a pack launched while a game runs")
	} else {
		t.Log(err)
	}
	if len(e.Launched) != 0 {
		t.Fatalf("launched: %v", e.Launched)
	}
}

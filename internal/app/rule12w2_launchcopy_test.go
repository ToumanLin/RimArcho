package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule12Copied reports whether a launch copy of Colony.rws was made.
func rule12Copied(e *testkit.Env) bool {
	e.App.WaitLaunchCopies()
	found := false
	filepath.WalkDir(filepath.Join(e.Home, "backups", "saves"), func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == "Colony.rws" {
			found = true
		}
		return nil
	})
	return found
}

// 12 §4.4 "Automatic copy at launch": a broken link counts as a warning that may cost a save
// only when its Mod is in the list launched: with the Mod out of the list the launch warns
// and copies nothing (automatic copies off).
func TestRule12BrokenLinkCopiesOnlyForListedMod(t *testing.T) {
	t.Parallel()
	e, target, _ := linkHealthEnv(t)
	g, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(g.UserDataRoot, "Saves", "Colony.rws"), "<savegame/>")
	e.MustRun("config", "set", "saves.launch_copy", "off")
	e.Junction(filepath.Join(e.Game, "Mods", "_Archo_extra_Known"), target)
	if err := os.RemoveAll(target); err != nil {
		t.Fatal(err)
	}
	out, code := e.Run("launch")
	if code != 0 || !strings.Contains(out, "_Archo_extra_Known") || strings.Contains(out, "copies the newest save") || rule12Copied(e) {
		t.Fatalf("a broken link of a Mod out of the list: exit %d\n%s", code, out)
	}
}

// 12 §4.4 "Automatic copy at launch": an ignored warning does not count: a pack built for
// another game version, its check ignored, launches without a copy (automatic copies off).
func TestRule12IgnoredWarningCopiesNothing(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("pack", "build", "old")
	p, err := e.App.ReadPack("old")
	if err != nil {
		t.Fatal(err)
	}
	p.Game = "1.5.4633 rev1261"
	b, _ := json.Marshal(p)
	dir := filepath.Join(e.App.PacksDir(), "old")
	e.WriteFile(filepath.Join(dir, "pack.json"), string(b))
	e.WriteFile(filepath.Join(dir, "userdata", "Saves", "Colony.rws"), "<savegame/>")
	e.MustRun("config", "set", "saves.launch_copy", "off")
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	if out := e.MustRun("pack", "launch", "old"); !strings.Contains(out, "copies the newest save") || !rule12Copied(e) {
		t.Fatalf("the pack's check is not a risk:\n%s", out)
	}
	if err := os.RemoveAll(filepath.Join(e.Home, "backups", "saves")); err != nil {
		t.Fatal(err)
	}
	e.Advance(time.Hour) // a new copy would get a folder of its own
	e.WriteFile(filepath.Join(dir, "userdata", "Saves", "Colony.rws"), "<savegame>played on</savegame>")
	e.MustRun("pack", "ignore", "old")
	e.MustRun("pack", "launch", "old")
	if rule12Copied(e) {
		t.Fatal("an ignored warning copied the save")
	}
}

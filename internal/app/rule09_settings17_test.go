package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule09SettingsNamed17: RimWorld 1.7 names a Mod's settings file after its folder and
// its package id, Config/Mod_<folder>-<packageId>_<Mod class>.xml (1.7.5028, 2026-12-09),
// where 1.6 writes Mod_<folder>_<Mod class>.xml (09 §3). On a 1.7 Game Config such a file is
// the Mod's: shown, never an orphan, and carried to the name a copy's folder gives it
// (1.1.11 regression round L1 bug 2).
func TestRule09SettingsNamed17(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	e.WriteMod(filepath.Join(e.SteamCMD, "1001"), testkit.Sample("tester.a", "A"))
	scanNow(t, e)
	cfg := filepath.Join(e.UserData, "Config")
	live := filepath.Join(cfg, "Mod_1001-tester.a_AMod.xml")
	e.WriteFile(live, `<SettingsBlock><ModSettings Class="A.Settings"><fast>True</fast></ModSettings></SettingsBlock>`)

	if out := e.MustRun("mod-settings", refOf(t, e, "A", source.Workshop)); !strings.Contains(out, "Mod_1001-tester.a_AMod.xml") || !strings.Contains(out, "fast: True") {
		t.Fatalf("mod-settings:\n%s", out)
	}
	if out := e.MustRun("mod-settings", "files"); !strings.Contains(out, "1 this list, 0 not in this list, 0 not installed") {
		t.Fatalf("the live file is listed as an orphan:\n%s", out)
	}
	if out := e.MustRun("mod-settings", "recycle", "--orphans", "--dry-run"); strings.Contains(out, "Mod_1001-tester.a_AMod.xml") {
		t.Fatalf("the orphan clean-up would recycle a live file:\n%s", out)
	}
	if out := e.MustRun("mod-settings", "set", refOf(t, e, "A", source.Workshop), "fast=off", "--dry-run"); !strings.Contains(out, "would change 1 value in Mod_1001-tester.a_AMod.xml") {
		t.Fatalf("set:\n%s", out)
	}

	// Played from a SteamCMD copy, the game reads the copy's 1.7 name: the settings go there.
	e.MustRun("swap", refOf(t, e, "A", source.Workshop), refOf(t, e, "A", source.SteamCMD))
	out := e.MustRun("save")
	if !strings.Contains(out, "Mod_1001-tester.a_AMod.xml → Mod__Archo_steamcmd_1001-tester.a_AMod.xml") {
		t.Fatalf("save:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(cfg, "Mod__Archo_steamcmd_1001_AMod.xml")); !os.IsNotExist(err) {
		t.Fatal("a 1.7 game got a settings file under 1.6's name")
	}
}

// TestRule09SettingsNamed16Carried17: a Config folder updated from 1.6 to 1.7 keeps 1.6's
// file names, which 1.7 no longer reads; the next write gives each Mod its 1.7 name from
// them, the 1.6 file staying (09 §3).
func TestRule09SettingsNamed16Carried17(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	cfg := filepath.Join(e.UserData, "Config")
	e.WriteFile(filepath.Join(cfg, "Mod_1001_AMod.xml"), "<SettingsBlock>1.6</SettingsBlock>")
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	scanNow(t, e)
	if out := e.MustRun("save"); !strings.Contains(out, "Mod_1001_AMod.xml → Mod_1001-tester.a_AMod.xml") {
		t.Fatalf("save:\n%s", out)
	}
	if got := readFile(t, filepath.Join(cfg, "Mod_1001-tester.a_AMod.xml")); got != "<SettingsBlock>1.6</SettingsBlock>" {
		t.Fatalf("carried %q", got)
	}
	if got := readFile(t, filepath.Join(cfg, "Mod_1001_AMod.xml")); got != "<SettingsBlock>1.6</SettingsBlock>" {
		t.Fatalf("the 1.6 file changed: %q", got)
	}
}

// TestRule09SettingsSetBothNames: a Workshop Mod's settings live under two names, its
// Workshop folder (a start with Steam) and its _Archo_ link (a direct start, 09 §3); a change
// with `archo mod-settings set` writes both, the link's name too when it has no file yet,
// and its preview names both (16 §2.9; 1.1.11 regression round W1 bug 6).
func TestRule09SettingsSetBothNames(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	cfg := filepath.Join(e.UserData, "Config")
	ws := filepath.Join(cfg, "Mod_1001_AMod.xml")
	linked := filepath.Join(cfg, app.SettingsFile(workshopLink(t, e.App, "tester.a"), "AMod"))
	e.WriteFile(ws, `<SettingsBlock><ModSettings Class="A.Settings"><scale>1</scale></ModSettings></SettingsBlock>`)
	ref := refOf(t, e, "A", source.Workshop)
	out := e.MustRun("mod-settings", "set", ref, "scale=2", "--dry-run")
	if !strings.Contains(out, "would change 1 value in Mod_1001_AMod.xml") || !strings.Contains(out, "would also write") || !strings.Contains(out, filepath.Base(linked)) {
		t.Fatalf("dry run:\n%s", out)
	}
	if _, err := os.Stat(linked); !os.IsNotExist(err) {
		t.Fatal("the dry run wrote")
	}
	out = e.MustRun("mod-settings", "set", ref, "scale=2")
	if !strings.Contains(out, "also written") {
		t.Fatalf("set:\n%s", out)
	}
	for _, p := range []string{ws, linked} {
		if got := readFile(t, p); !strings.Contains(got, "<scale>2</scale>") {
			t.Fatalf("%s: %q", filepath.Base(p), got)
		}
	}
}

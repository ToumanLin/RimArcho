package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule09SettingsNamed17: RimWorld 1.7 names a Mod's settings file after its folder, as
// 1.6 does: Config/Mod_<folder>_<Mod class>.xml (1.7.5041, 2026-12-22, 200 settings windows;
// 1.7.5028's code the same; 09 §3). On a 1.7 Game Config that file is read and changed, and a
// copy's folder gets its own from it.
func TestRule09SettingsNamed17(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5041 rev1065")
	e.WriteMod(filepath.Join(e.SteamCMD, "1001"), testkit.Sample("tester.a", "A"))
	scanNow(t, e)
	cfg := filepath.Join(e.UserData, "Config")
	live := filepath.Join(cfg, "Mod_1001_AMod.xml")
	e.WriteFile(live, `<SettingsBlock><ModSettings Class="A.Settings"><fast>True</fast></ModSettings></SettingsBlock>`)
	ref := refOf(t, e, "A", source.Workshop)
	if out := e.MustRun("mod-settings", ref); !strings.Contains(out, "Mod_1001_AMod.xml") || !strings.Contains(out, "fast: True") {
		t.Fatalf("mod-settings:\n%s", out)
	}
	e.MustRun("mod-settings", "set", ref, "fast=off")
	if got := readFile(t, live); !strings.Contains(got, "<fast>False</fast>") {
		t.Fatalf("the game's file did not change: %q", got)
	}

	// Played from a SteamCMD copy, the game reads the copy's name: the settings go there.
	e.MustRun("swap", ref, refOf(t, e, "A", source.SteamCMD))
	if out := e.MustRun("save"); !strings.Contains(out, "→ Mod__Archo_steamcmd_1001_AMod.xml") {
		t.Fatalf("save:\n%s", out)
	}
	if m, _ := filepath.Glob(filepath.Join(cfg, "*tester.a*")); len(m) > 0 {
		t.Fatalf("files under a name the game never reads: %v", m)
	}
}

// TestRule09SettingsPackagedName: RimArcho 1.2.0 wrote changes on 1.7 to
// Mod_<folder>-<packageId>_<Mod class>.xml, which no game reads. Such a file is the Mod's,
// never an orphan; the next write to the game takes it over the game's own file when it is
// the newer one, and leaves a newer file of the game alone (09 §3).
func TestRule09SettingsPackagedName(t *testing.T) {
	t.Parallel()
	for _, newer := range []bool{true, false} {
		e := loadoutEnv(t)
		e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5041 rev1065")
		scanNow(t, e)
		cfg := filepath.Join(e.UserData, "Config")
		live, ours := filepath.Join(cfg, "Mod_1001_AMod.xml"), filepath.Join(cfg, "Mod_1001-tester.a_AMod.xml")
		e.WriteFile(live, "<SettingsBlock>game</SettingsBlock>")
		e.WriteFile(ours, "<SettingsBlock>changed here</SettingsBlock>")
		at := time.Now().Add(-time.Hour)
		if newer {
			at = time.Now().Add(-3 * time.Hour)
		}
		if err := os.Chtimes(live, at, at); err != nil {
			t.Fatal(err)
		}
		at = time.Now().Add(-2 * time.Hour)
		if err := os.Chtimes(ours, at, at); err != nil {
			t.Fatal(err)
		}
		if out := e.MustRun("mod-settings", "recycle", "--orphans", "--dry-run"); strings.Contains(out, "Mod_1001-tester.a_AMod.xml") {
			t.Fatalf("taken for an orphan:\n%s", out)
		}
		e.MustRun("save")
		want := "<SettingsBlock>game</SettingsBlock>"
		if newer {
			want = "<SettingsBlock>changed here</SettingsBlock>"
		}
		if got := readFile(t, live); got != want {
			t.Fatalf("changed here later: %v: the game's file has %q", newer, got)
		}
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

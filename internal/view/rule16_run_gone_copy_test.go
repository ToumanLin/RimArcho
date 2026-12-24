package view_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule16RunModGoneCountsCopies: after the list was edited, a Mod of the last run is "no
// longer in the list" only when no copy of it is enabled: locking its version changes the
// copy, not the Mod (16 §2.4; VM V1 2026-12-23).
func TestRule16RunModGoneCountsCopies(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Deco"), testkit.Mod{PackageID: "tester.deco", Name: "Deco", Author: "Tester", Files: map[string]string{
		"Defs/D.xml": "<Defs><ThingDef><defName>Deco_Thing</defName><bogus>1</bogus></ThingDef></Defs>\n"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.deco")
	os.Chtimes(e.ModsConfig, e.Now().Add(-time.Hour), e.Now().Add(-time.Hour))
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	e.RecordLaunch(e.Now().Add(-30 * time.Minute))
	log := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(log, "Mono path[0] = 'x'\nRimWorld 1.6.4633 rev1261\n\n"+
		"XML error: <bogus>1</bogus> doesn't correspond to any field in type ThingDef. Context: <ThingDef><defName>Deco_Thing</defName><bogus>1</bogus></ThingDef>\n\n")
	os.Chtimes(log, e.Now(), e.Now())
	e.App.LazyLog, e.App.LogCacheOnly = false, false
	needsOf(t, e) // reads the log while the list is the one that ran

	gone := func(step string) bool {
		t.Helper()
		n := needsOf(t, e)
		if n.Run == nil || !n.Run.Changed || len(n.Run.Mods) != 1 {
			t.Fatalf("%s: run %+v", step, n.Run)
		}
		return n.Run.Mods[0].Gone
	}
	e.MustRun("pin", "tester.deco")
	if gone("locked") {
		t.Error("a locked copy is enabled, yet the Mod is said to have left the list")
	}
	e.MustRun("disable", "tester.deco")
	if !gone("disabled") {
		t.Error("a disabled Mod is still said to be in the list")
	}
}

package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// blameReport attributes text with these Mods enabled, in this order: Failer (ModA.dll),
// Caller (ModB.dll), Coder (LogRefs.dll).
func blameReport(t *testing.T, text string) (*testkit.Env, *app.LogReport) {
	t.Helper()
	e := testkit.New(t)
	active := []string{"ludeon.rimworld"}
	for _, m := range [][2]string{{"Failer", "ModA.dll"}, {"Caller", "ModB.dll"}, {"Coder", "LogRefs.dll"}} {
		dir := filepath.Join(e.Game, "Mods", m[0])
		pkg := "tester." + m[0]
		e.WriteMod(dir, testkit.Mod{PackageID: pkg, Name: m[0], Author: "Tester"})
		b, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), m[1]))
		if err != nil {
			t.Fatal(err)
		}
		e.WriteFile(filepath.Join(dir, "Assemblies", m[1]), string(b))
		active = append(active, pkg)
	}
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	rep, err := e.App.AnalyzeLogText(text)
	if err != nil {
		t.Fatal(err)
	}
	return e, rep
}

// TestRule06SavedReferenceNamesNoReader: "Could not load reference to T named N" is Scribe
// looking up a def by the name the save stored. The Mod whose ExposeData reads the value back
// is on the stack, but what is gone is the Mod that defined N when the game was saved: the
// reader is mentioned, never the source (06 §3).
func TestRule06SavedReferenceNamesNoReader(t *testing.T) {
	t.Parallel()
	e, rep := blameReport(t, `RimWorld 1.6.4633 rev1261
Could not load reference to Verse.ThingDef named Gone_Thing
  at Verse.Scribe_Defs.Look (T& value, System.String label) [0x00000] in <abc>:0
  at ModB.Boot.ExposeData () [0x00000] in <abc>:0
`)
	roles, text := ruleCluster(t, e, rep, "Could not load reference")
	if roles["tester.caller"] != "mentioned" {
		t.Errorf("the Mod that reads the reference back: want mentioned, got %v\n%s", roles, text)
	}
}

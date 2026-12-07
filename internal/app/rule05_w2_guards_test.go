package app_test

import (
	"path/filepath"
	"regexp"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 05 §3 "AnalysisKey": the first 24 hex digits of a hash over the analyzer versions, the game
// major.minor and each included Instance's ID, snapshot and position: it changes when the
// enabled order changes, when an included disabled Mod's snapshot changes and for another
// game version, and stays the same when nothing changed.
func TestRule05AnalysisKeyInputs(t *testing.T) {
	e := testkit.New(t)
	def := func(n string) map[string]string {
		return map[string]string{"Defs/A.xml": `<Defs><ThingDef><defName>` + n + `</defName></ThingDef></Defs>`}
	}
	e.AddWorkshop("9201", testkit.Mod{PackageID: "test.r05a", Name: "R05 A", Files: def("A")})
	e.AddWorkshop("9202", testkit.Mod{PackageID: "test.r05b", Name: "R05 B", Files: def("B")})
	off := e.AddWorkshop("9203", testkit.Mod{PackageID: "test.r05c", Name: "R05 C", Files: def("C")})
	e.WriteModsConfig("1.6", "ludeon.rimworld", "test.r05a", "test.r05b")
	e.AddEnv(false)
	e.MustRun("scan")
	key := func(mm string) string {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		return e.App.AnalysisKey(st, mm)
	}
	k1 := key("")
	if !regexp.MustCompile(`^[0-9a-f]{24}$`).MatchString(k1) {
		t.Fatalf("key %q is not 24 hex digits", k1)
	}
	if key("") != k1 {
		t.Fatal("the key changed with nothing changed")
	}
	if key("1.5") == k1 {
		t.Error("another game version gives the same key")
	}
	e.WriteFile(filepath.Join(off, "Defs", "A.xml"), `<Defs><ThingDef><defName>C2</defName></ThingDef></Defs>`)
	e.MustRun("scan")
	k2 := key("")
	if k2 == k1 {
		t.Error("a changed snapshot of an included disabled Mod gives the same key")
	}
	e.WriteModsConfig("1.6", "ludeon.rimworld", "test.r05b", "test.r05a")
	e.MustRun("scan")
	if key("") == k2 {
		t.Error("another enabled order gives the same key")
	}
}

// 05 §4.3.1: harmony.multi-transpiler is never a pre-launch finding (app.LaunchChecks).
func TestRule05MultiTranspilerNotAtLaunch(t *testing.T) {
	t.Parallel()
	for _, c := range app.LaunchChecks {
		if c.Code == "harmony.multi-transpiler" {
			t.Errorf("LaunchChecks holds %s", c.Code)
		}
	}
}

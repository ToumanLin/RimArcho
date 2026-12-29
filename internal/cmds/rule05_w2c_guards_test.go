package cmds_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/modsec"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 05 §4.5: problems lists the first 5 problems of the current log under it; the rest are one
// --code log call away.
func TestRule05ProblemsShowFiveOfTheLog(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	log := testkit.FixtureLog(filepath.Join(e.Game, "Mods", "Compat", "Patches", "Compat.xml"))
	for i := range 9 {
		log += fmt.Sprintf("Exception in Tester%d.Tick: System.NullReferenceException: Object reference not set to an instance of an object\n  at Tester%d.Comp.Tick () [0x00000] in <00000000000000000000000000000000>:0\n", i, i)
	}
	p := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(p, log)
	os.Chtimes(p, e.Now(), e.Now())
	out := e.MustRun("problems")
	_, logs, _ := strings.Cut(out, "\n  logs:\n")
	if n := strings.Count(logs, " log."); n != 5 || !strings.Contains(logs, "… 8 more (archo problems --code log)") {
		t.Errorf("%d rows of the current log, want 5 and the rest folded:\n%s", n, out)
	}
}

// TestAnalyzeSaysWhatSecurityLeft: a check spends up to app.SecurityCheckWait reading the
// enabled Mods that have no security report, so a list just checked can take as long again
// (VM 2026-12-23: 701 Mods, 9 s of every repeat). archo analyze says how many are left and
// that archo scan reads them; with every Mod read it says nothing of it and does not wait.
func TestAnalyzeSaysWhatSecurityLeft(t *testing.T) {
	e := testkit.New(t)
	e.AddWorkshop("3000000601", testkit.Mod{PackageID: "tester.a", Name: "A", Files: map[string]string{"Assemblies/A.dll": "a"}})
	e.AddWorkshop("3000000602", testkit.Mod{PackageID: "tester.b", Name: "B", Files: map[string]string{"Assemblies/B.dll": "b"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a", "tester.b")
	e.AddEnv(false)
	e.MustRun("scan")
	if err := os.RemoveAll(filepath.Join(e.Home, "cache", "security")); err != nil {
		t.Fatal(err)
	}
	wait := app.SecurityCheckWait
	app.SecurityCheckWait = 0
	release := make(chan struct{}) // a slow disk: no Mod is read before the check ends
	stuck := func(string) { <-release }
	modsec.ReadHook.Store(&stuck)
	out := e.MustRun("analyze")
	modsec.ReadHook.Store(nil)
	close(release)
	app.SecurityCheckWait = wait
	if !strings.Contains(out, "of 2 active mods not read yet") || !strings.Contains(out, "archo scan") {
		t.Fatalf("a check cut short does not say what it left:\n%s", out)
	}
	e.MustRun("scan")
	// a check that waits takes all of this, which no slow machine needs for two Mods
	// (7.8 s in the race job, 2026-12-29)
	app.SecurityCheckWait = 2 * time.Minute
	defer func() { app.SecurityCheckWait = wait }()
	start := time.Now()
	if out := e.MustRun("analyze"); strings.Contains(out, "not read yet") {
		t.Fatalf("every Mod is read:\n%s", out)
	}
	if d := time.Since(start); d > time.Minute {
		t.Fatalf("a check with every Mod read took %v", d)
	}
}

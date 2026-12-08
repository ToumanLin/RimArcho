package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 05 §3: the feedback report carries the last check's slowest operation ("Mod file:line" and
// its ms) and how many operations were not simulated as one line.
func TestRule05W3FFeedbackCheckLineCarriesSlowOps(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Mod{PackageID: "tester.a", Name: "A", Files: map[string]string{"Defs/A.xml": `<Defs><ThingDef><defName>A</defName></ThingDef></Defs>`}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze")
	if _, err := e.App.Store.DB.Exec(`UPDATE analysis SET stats=json_set(coalesce(stats,'{}'),'$.SlowOps',2,'$.SlowestOp','A Patches/P.xml:3','$.SlowestMs',1234)`); err != nil {
		t.Fatal(err)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	line := feedbackCheckLine(e.App, st)
	if !strings.Contains(line, "slowest A Patches/P.xml:3, 1234 ms") || !strings.Contains(line, "2 not simulated (too slow)") || strings.Contains(line, "\n") {
		t.Errorf("check line %q", line)
	}
}

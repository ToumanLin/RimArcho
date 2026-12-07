package cmds_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

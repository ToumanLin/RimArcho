package cmds_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule12W3FAModsNamesListOnlyAfter: saves show --mods lists the save's Mods in load
// order, then names the list's Mods the save lacks, marked "only in the list" (12 §4.3).
func TestRule12W3FAModsNamesListOnlyAfter(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	e.WriteSave("Short.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "tester.alpha"},
		Names: []string{"Core", "Alpha"}, ModTime: e.Now().Add(-5 * time.Minute)})
	out := e.MustRun("saves", "show", "Short", "--mods")
	alpha, beta := strings.Index(out, "Alpha"), -1
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "Beta") && strings.Contains(line, "only in the list") {
			beta = strings.Index(out, line)
		}
	}
	if alpha < 0 || beta < alpha {
		t.Fatalf("want Beta marked only in the list after the save's Mods:\n%s", out)
	}
}

// 12 §4.4: saves fix --launch launches only when the save can load; a cut-off save is
// not started, and the reason is said.
func TestRule12W3FBFixLaunchRefusesBrokenSave(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	fakeSteam(e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	out, _ := e.Run("saves", "fix", "Broken", "--launch")
	if len(e.Launched) != 0 {
		t.Fatalf("a save that cannot load was launched:\n%s", out)
	}
	if !strings.Contains(out, "not started: the save cannot load") {
		t.Fatalf("saves fix Broken --launch does not say why it did not start:\n%s", out)
	}
}

package cmds_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule13PlanNewFromAnotherPlan: 13 §4.2: `plan new --from <another plan's name>` says how
// to copy that plan, not that a file of that name is missing (VM V1 2026-12-23).
func TestRule13PlanNewFromAnotherPlan(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("plan", "new", "raid")
	e.MustRun("plan", "new", "second")
	for from, want := range map[string]string{
		"raid":      "archo plan use raid first, then --from current",
		"plan:raid": "archo plan use raid first, then --from current",
		"nothing":   "no list file nothing",
	} {
		out, code := e.Run("plan", "new", "copy", "--from", from)
		if code == 0 || !strings.Contains(out, want) || strings.Contains(out, "cannot find") {
			t.Errorf("--from %s: exit %d\n%s", from, code, out)
		}
	}
}

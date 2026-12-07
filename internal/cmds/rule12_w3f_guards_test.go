package cmds_test

import (
	"strings"
	"testing"
)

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

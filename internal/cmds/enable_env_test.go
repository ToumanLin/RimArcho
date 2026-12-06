package cmds_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestEnableRefsWithEnv (V2 1.1.10 bug 12): enable ws:/pkg: with --env naming another Game
// Config finds the Mods of that Game Config, as move does.
func TestEnableRefsWithEnv(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("2001", testkit.Mod{PackageID: "tester.wsone", Name: "WS One"})
	e.AddWorkshop("2002", testkit.Mod{PackageID: "tester.wstwo", Name: "WS Two"})
	e.AddEnv(false)
	e.MustRun("scan")
	other := e.OtherGame("other-game", "1.6.4633 rev1261")
	e.WriteMod(filepath.Join(other, "Mods", "Own"), testkit.Mod{PackageID: "tester.own", Name: "Own Mod"})
	e.MustRun("env", "add", "other", "--game", other, "--user-data", e.UserData, "--workshop", e.Workshop)
	e.MustRun("env", "use", "main")
	e.App.EnvName = "other"
	e.MustRun("scan")
	for _, ref := range []string{"ws:2001", "pkg:tester.wstwo", "tester.own"} {
		if out, code := e.Run("enable", ref); code != 0 {
			t.Fatalf("enable %s --env other: exit %d\n%s", ref, code, out)
		}
	}
	if out, code := e.Run("move", "ws:2001", "--to", "1"); code != 0 {
		t.Fatalf("move ws:2001 --env other: exit %d\n%s", code, out)
	}
	out := e.MustRun("list", "--active")
	for _, n := range []string{"WS One", "WS Two", "Own Mod"} {
		if !strings.Contains(out, n) {
			t.Fatalf("--env other list lacks %s:\n%s", n, out)
		}
	}
	e.App.EnvName = ""
	if out := e.MustRun("list", "--active"); strings.Contains(out, "WS One") {
		t.Fatalf("the current Game Config's list changed:\n%s", out)
	}
}

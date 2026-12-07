package cmds_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 17 §7.3 "Lazy log parsing": `status` and `mod` (MCP status, get_mod) never parse the log;
// they use a stored report only. `log` parses it.
func TestRule17StatusAndModNeverParseTheLog(t *testing.T) {
	e := testkit.New(t)
	e.HarmonyLogFixture()
	logPath := filepath.Join(e.UserData, "Player.log")
	for _, argv := range [][]string{{"status"}, {"mod", "pkg:tester.moda"}} {
		if out, code := e.Run(argv...); code != cmds.ExitOK {
			t.Fatalf("%v: exit %d\n%s", argv, code, out)
		}
		if _, err := e.App.CachedLog(logPath); err == nil {
			t.Fatalf("%v parsed Player.log", argv)
		}
	}
	e.MustRun("log")
	if _, err := e.App.CachedLog(logPath); err != nil {
		t.Fatalf("`log` left no stored report, so the check above proves nothing: %v", err)
	}
}

// 17 §2.2 "Migration": an agent or MCP caller can turn network.fallback (and
// network.research) off but cannot give consent; the player can.
func TestRule17AgentCannotConsent(t *testing.T) {
	e := testkit.New(t)
	mcp := cmds.ForMCP(context.Background())
	for _, key := range []string{"network.fallback", "network.research"} {
		out, code := cmds.ExecuteContext(mcp, e.App, []string{"config", "set", key, "on"})
		if code == cmds.ExitOK || !strings.Contains(out, "only the player") {
			t.Errorf("MCP turned on %s: exit %d\n%s", key, code, out)
		}
		if got := cmds.Setting(e.App, key); got == "on" {
			t.Errorf("%s is on after the MCP refusal", key)
		}
		if out, code := cmds.ExecuteContext(mcp, e.App, []string{"config", "set", key, "off"}); code != cmds.ExitOK {
			t.Errorf("MCP could not turn %s off: exit %d\n%s", key, code, out)
		}
		if out, code := e.Run("config", "set", key, "on"); code != cmds.ExitOK {
			t.Errorf("the player could not turn %s on: exit %d\n%s", key, code, out)
		}
	}
}

package cmds_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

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

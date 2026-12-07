package mcp_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
)

// 16 §3.8: MCP set_player_data tag_order is the CLI's tag order for the first Mod.
func TestRule163MCPTagOrder(t *testing.T) {
	t.Parallel()
	got := strings.Join(mcp.PlayerArgv(mcp.PlayerIn{Action: "tag_order", Refs: []string{"pkg:tester.a"}, Tags: []string{"two", "one"}}), " ")
	if got != "tag order pkg:tester.a two one" {
		t.Fatalf("argv %q", got)
	}
}

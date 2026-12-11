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

// 07 §6.1: MCP set_player_data answers suggested tags as the CLI's tag adopt, hide, unhide
// (first Mod), off, on and map (text: the player's tag; empty: its own name again).
func TestRule07MCPSuggestionAnswers(t *testing.T) {
	t.Parallel()
	for in, want := range map[*mcp.PlayerIn]string{
		{Action: "suggestion_adopt", Refs: []string{"pkg:tester.a"}, Tags: []string{"weapons"}}:  "tag adopt pkg:tester.a weapons",
		{Action: "suggestion_hide", Refs: []string{"pkg:tester.a"}, Tags: []string{"weapons"}}:   "tag hide pkg:tester.a weapons",
		{Action: "suggestion_unhide", Refs: []string{"pkg:tester.a"}, Tags: []string{"weapons"}}: "tag unhide pkg:tester.a weapons",
		{Action: "suggestion_off", Tags: []string{"genes"}}:                                      "tag off genes",
		{Action: "suggestion_on", Tags: []string{"genes"}}:                                       "tag on genes",
		{Action: "suggestion_map", Tags: []string{"genes"}, Text: "xeno"}:                        "tag map genes xeno",
		{Action: "suggestion_map", Tags: []string{"genes"}}:                                      "tag map genes",
	} {
		if got := strings.Join(mcp.PlayerArgv(*in), " "); got != want {
			t.Errorf("%s: argv %q, want %q", in.Action, got, want)
		}
	}
}

package mcp_test

import (
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
)

// 07 §7.6: manage_plans maps follow, unfollow and sync to plan follow/unfollow/sync, sync
// with --check and --dry-run as asked (the tool is marked destructive as a whole:
// TestToolsAndAnnotations).
func TestRule07ManagePlansFollowArgv(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		in   mcp.PlansIn
		want []string
	}{
		{mcp.PlansIn{Action: "follow", Name: "raid", Collection: "3000000001", Mode: "notify"}, []string{"plan", "follow", "raid", "3000000001", "--mode", "notify"}},
		{mcp.PlansIn{Action: "unfollow", Name: "raid", Collection: "3000000001"}, []string{"plan", "unfollow", "raid", "3000000001"}},
		{mcp.PlansIn{Action: "sync", Name: "raid"}, []string{"plan", "sync", "raid"}},
		{mcp.PlansIn{Action: "sync", Name: "raid", Check: true, DryRun: true}, []string{"plan", "sync", "raid", "--check", "--dry-run"}},
	} {
		if got := mcp.PlansArgv(c.in); !slices.Equal(got, c.want) {
			t.Errorf("%+v: %q, want %q", c.in, got, c.want)
		}
	}
}

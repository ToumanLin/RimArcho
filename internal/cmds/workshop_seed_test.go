package cmds_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule13WorkshopSeed: only a direct player CLI may preview or apply either
// step of Workshop seeding (13 §1.3, 11 §1).
func TestRule13WorkshopSeed(t *testing.T) {
	e := testkit.New(t)
	shell := cmds.FromShell(context.Background())
	for _, name := range []string{"seed", "seed-subscribe"} {
		base := []string{"workshop", name}
		help := e.MustRun("workshop", name, "--help")
		for _, s := range []string{"<ids...>", "--apply", "preview", "Exit Steam", "restart Steam manually", "seed-subscribe"} {
			if !strings.Contains(help, s) {
				t.Fatalf("%s missing %q: %s", name, s, help)
			}
		}
		if name == "seed-subscribe" {
			if err := cmds.Check(append(base, "101", "--apply", "--wait")); err != nil {
				t.Fatal(err)
			}
			t.Setenv(oplog.EnvVar, oplog.CLI)
			if out, code := cmds.ExecuteContext(shell, e.App, append(base, "101", "--wait")); code == 0 || !strings.Contains(out, "--wait requires --apply") {
				t.Fatal(out, code)
			}
		}
		for _, args := range [][]string{nil, {"--apply"}, {"101", "--force"}} {
			if cmds.Check(append(base, args...)) == nil {
				t.Fatalf("%s accepted %v", name, args)
			}
		}
		for _, args := range [][]string{{"101"}, {"101", "102", "--apply"}} {
			argv := append(base, args...)
			if err := cmds.Check(argv); err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct {
				ctx    context.Context
				origin string
			}{
				{context.Background(), oplog.CLI}, {cmds.ForMCP(shell), oplog.CLI}, {shell, oplog.Agent}, {shell, oplog.MCP}, {shell, oplog.GUI}, {shell, oplog.Auto},
			} {
				t.Setenv(oplog.EnvVar, tc.origin)
				if out, code := cmds.ExecuteContext(tc.ctx, e.App, argv); code != cmds.ExitError || !strings.Contains(out, "only the player") {
					t.Fatalf("%s %v: %d %s", tc.origin, argv, code, out)
				}
			}
		}
	}
}

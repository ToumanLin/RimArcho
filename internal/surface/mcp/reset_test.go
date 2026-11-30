package mcp_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// save_loadout and launch_game refuse while the question about a game list without mods is
// open (07 §4.3 "Reset"), and name the tool call for each answer.
func TestResetQuestionRefusal(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.a", "Alpha"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a")
	e.WriteFile(filepath.Join(e.Steam, "steam.exe"), "")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("save")
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	file := e.ReadModsConfig()
	cs := connect(t, e)
	for _, tool := range []string{"save_loadout", "launch_game"} {
		for _, dry := range []bool{true, false} {
			out, isErr := call(t, cs, tool, map[string]any{"dry_run": dry})
			for _, want := range []string{"nothing was written", "keep my list: edit_loadout action=ignore_external", "use the game's list: edit_loadout action=checkout version=v3",
				"plan_history action=diff from=v3 to=workspace"} {
				if !isErr || !strings.Contains(out, want) {
					t.Fatalf("%s dry_run=%v lacks %q (error %v):\n%s", tool, dry, want, isErr, out)
				}
			}
		}
	}
	if e.ReadModsConfig() != file || len(e.Launched) != 0 {
		t.Fatal("a refused call wrote or launched")
	}
	if out, _ := call(t, cs, "status", nil); !strings.Contains(out, "question: ") || !strings.Contains(out, "edit_loadout action=ignore_external") {
		t.Fatalf("status:\n%s", out)
	}
	if out, isErr := call(t, cs, "edit_loadout", map[string]any{"action": "ignore_external"}); isErr {
		t.Fatal(out)
	}
	if out, isErr := call(t, cs, "save_loadout", map[string]any{"dry_run": false}); isErr || !strings.Contains(e.ReadModsConfig(), "tester.a") {
		t.Fatalf("save after keeping:\n%s", out)
	}
}

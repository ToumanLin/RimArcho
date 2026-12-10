package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 17 §5: the AppImage's runtime mounts it read-only at a folder that changes on every start,
// so what outlives the run names the .AppImage file: MCP clients and the agent start it for
// `mcp` (14 §4, 15 §7.2), and uninstall deletes that file, not the mount's files (02 §1).
func TestRule17AppImageNamesItsFile(t *testing.T) {
	e := testkit.New(t)
	img := filepath.Join(t.TempDir(), "RimArcho-1.2.0-x86_64.AppImage")
	e.WriteFile(img, "AppImage")
	e.App.AppImage = img
	e.App.SelfProgram = filepath.Join(t.TempDir(), ".mount_RimArcABC", "usr", "bin")

	c, err := e.App.MCPConfig()
	if err != nil || c.Exe != img {
		t.Fatalf("MCP config program = %q, %v; want the AppImage file", c.Exe, err)
	}

	if err := e.App.WriteAgentConfig(e.App.AgentStatus()); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(e.App.AgentConfigDir(), "pi", "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var mcp struct {
		Servers map[string]struct{ Command string } `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &mcp); err != nil || mcp.Servers["archo"].Command != img {
		t.Fatalf("agent's archo command = %q, %v; want the AppImage file", mcp.Servers["archo"].Command, err)
	}

	p, err := e.App.PlanUninstall(app.UninstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var prog []*app.UninstallItem
	for _, s := range p.Steps {
		if s.Key == app.UnProgram {
			prog = s.Items
		}
	}
	if len(prog) != 1 || prog[0].Path != img || prog[0].Do != app.DoLater {
		t.Fatalf("program items: %+v", prog)
	}
	if !slices.Equal(p.AfterExit.Files, []string{img}) || slices.Contains(p.AfterExit.Dirs, e.App.SelfProgram) || len(p.AfterExit.Empty) != 0 {
		t.Fatalf("after exit: %+v", p.AfterExit)
	}
}

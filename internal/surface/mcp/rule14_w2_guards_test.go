package mcp_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 14 §1: only stdio is supported: the MCP server code imports no networking package, so
// `archo mcp` never opens a port.
func TestRule14StdioOnlyNoPort(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		pf, err := parser.ParseFile(fset, f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range pf.Imports {
			p, _ := strconv.Unquote(im.Path.Value)
			if p == "net" || strings.HasPrefix(p, "net/") {
				t.Errorf("%s imports %s: the MCP server speaks stdio only", f, p)
			}
		}
	}
	b, err := os.ReadFile("server.go")
	if err != nil || !strings.Contains(string(b), "&sdk.StdioTransport{}") {
		t.Errorf("Run no longer serves over sdk.StdioTransport (%v)", err)
	}
}

// 14 §3: tools and guide topics never depend on skills/rimworld-probe: neither the
// Instructions, a tool description nor a guide topic names it or a skill.
func TestRule14NoProbeSkillDependency(t *testing.T) {
	texts := map[string]string{"Instructions": mcp.Instructions}
	for _, d := range mcp.Catalog() {
		texts["tool "+d.Name] = d.Description
	}
	for _, topic := range cmds.GuideTopics() {
		text, _ := cmds.Guide(topic)
		texts["guide "+topic] = text
	}
	for where, s := range texts {
		l := strings.ToLower(s)
		if strings.Contains(l, "rimworld-probe") || strings.Contains(l, "skills/") || strings.Contains(l, "skill") {
			t.Errorf("%s depends on a skill:\n%s", where, s)
		}
	}
}

// 13 §1.2: a tool's write goes through the same operation functions and undo history as
// the interface: an edit made with edit_loadout is the CLI's (and the window's) `undo`.
func TestRule13ToolWritesShareUndo(t *testing.T) {
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Lamp"), testkit.Sample("test.lamp", "Lamp"))
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	cs := connect(t, e)
	if out, isErr := call(t, cs, "edit_loadout", map[string]any{"action": "enable", "refs": []string{"pkg:test.lamp"}}); isErr {
		t.Fatal(out)
	}
	if out := e.MustRun("history"); !strings.Contains(out, "Lamp") {
		t.Fatalf("the tool's edit is not in the history:\n%s", out)
	}
	e.MustRun("undo")
	if out := e.MustRun("list", "--active"); strings.Contains(out, "Lamp") {
		t.Errorf("undo did not revert the tool's edit:\n%s", out)
	}
}

// 13 §1.2: save_loadout says it saves without starting the game; the DDS encoder's
// download has no tool (manage_textures never runs `textures tool`).
func TestRule13SaveWordingAndNoEncoderTool(t *testing.T) {
	for _, d := range mcp.Catalog() {
		if d.Name == "save_loadout" && !strings.Contains(d.Description, "without starting it") {
			t.Errorf("save_loadout: %s", d.Description)
		}
		if strings.Contains(d.Name, "encoder") || strings.Contains(d.Name, "todds") {
			t.Errorf("tool %s downloads the encoder", d.Name)
		}
	}
	for _, act := range []string{"tool", "install", "status", "optimize", "clean"} {
		if argv := mcp.TexturesArgv(mcp.TexturesIn{Action: act}); len(argv) > 1 && argv[1] == "tool" {
			t.Errorf("manage_textures action=%s runs %v", act, argv)
		}
	}
}

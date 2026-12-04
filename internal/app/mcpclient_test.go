package app_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

type mcpServerEntry struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// The snippets connect each client to this program's `archo mcp` (14 §4): the absolute path,
// args ["mcp"], each client's own key, and a TOML string Codex reads back unchanged.
func TestMCPConfigSnippets(t *testing.T) {
	exe := filepath.Join(string(filepath.Separator)+"Games", "RimArcho", "archo.exe")
	cfg := app.MCPConfigFor(exe, false)
	if cfg.Exe != exe || cfg.Moves != "" {
		t.Fatalf("%+v", cfg)
	}
	var common struct{ MCPServers map[string]mcpServerEntry }
	if err := json.Unmarshal([]byte(cfg.Snippet), &common); err != nil {
		t.Fatal(err, cfg.Snippet)
	}
	if e := common.MCPServers[app.MCPServerName]; e.Command != exe || len(e.Args) != 1 || e.Args[0] != "mcp" || e.Type != "" {
		t.Fatalf("%+v", e)
	}
	for _, name := range app.MCPClientNames {
		cl, ok := cfg.Client(name)
		if !ok || cl.Where == "" || cl.Snippet == "" || cl.Title == "" {
			t.Fatalf("client %s: %+v", name, cl)
		}
		if !cl.JSON {
			continue
		}
		var m map[string]map[string]mcpServerEntry
		if err := json.Unmarshal([]byte(cl.Snippet), &m); err != nil {
			t.Fatal(name, err)
		}
		key := "mcpServers"
		if name == "vscode" {
			key = "servers" // VS Code's own key; "type" is required there
		}
		e, ok := m[key][app.MCPServerName]
		if !ok || e.Command != exe || (name == "vscode" || name == "cursor") != (e.Type == "stdio") {
			t.Fatalf("%s: %s", name, cl.Snippet)
		}
	}
	codex, _ := cfg.Client("codex")
	if !strings.Contains(codex.Snippet, "command = '"+exe+"'\n") || !strings.Contains(codex.Snippet, "[mcp_servers.rimarcho]") {
		t.Fatal(codex.Snippet)
	}
	for _, name := range []string{"claude-code", "codex"} {
		if cl, _ := cfg.Client(name); !strings.HasSuffix(cl.Run, ` rimarcho -- "`+exe+`" mcp`) {
			t.Fatal(name, cl.Run)
		}
	}
}

// A path the program will leave says so: a Steam Workshop copy, a development build.
func TestMCPConfigSaysWhenThePathMoves(t *testing.T) {
	ws := filepath.Join(string(filepath.Separator)+"Steam", "steamapps", "workshop", "content", "294100", "3835688284", "archo.exe")
	if c := app.MCPConfigFor(ws, false); c.Moves != "workshop" {
		t.Fatal(c.Moves)
	}
	if c := app.MCPConfigFor(ws, true); c.Moves != "workshop" {
		t.Fatal("workshop wins over dev:", c.Moves)
	}
	if c := app.MCPConfigFor(filepath.Join(t.TempDir(), "archo.exe"), true); c.Moves != "dev" {
		t.Fatal(c.Moves)
	}
	// an apostrophe cannot stand in a TOML literal string
	odd := filepath.Join(string(filepath.Separator)+"Users", "O'Brien", "archo.exe")
	codex, _ := app.MCPConfigFor(odd, false).Client("codex")
	want, _ := json.Marshal(odd)
	if !strings.Contains(codex.Snippet, "command = "+string(want)+"\n") {
		t.Fatal(codex.Snippet)
	}
}

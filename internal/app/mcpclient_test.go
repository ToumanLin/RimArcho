package app_test

import (
	"encoding/json"
	"path/filepath"
	"runtime"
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
// the grouped set (14 §3), each client's own key, and a TOML string Codex reads back unchanged.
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
	if e := common.MCPServers[app.MCPServerName]; e.Command != exe || strings.Join(e.Args, " ") != "mcp --tools grouped" || e.Type != "" {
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
		if !ok || e.Command != exe || strings.Join(e.Args, " ") != "mcp --tools grouped" || (name == "vscode" || name == "cursor") != (e.Type == "stdio") {
			t.Fatalf("%s: %s", name, cl.Snippet)
		}
	}
	codex, _ := cfg.Client("codex")
	quotedExe, _ := json.Marshal(exe)
	if !strings.Contains(codex.Snippet, "command = "+string(quotedExe)+"\n") || !strings.Contains(codex.Snippet, "[mcp_servers.rimarcho]") || !strings.Contains(codex.Snippet, `args = ["mcp", "--tools", "grouped"]`) {
		t.Fatal(codex.Snippet)
	}
	for _, name := range []string{"claude-code", "codex"} {
		if cl, _ := cfg.Client(name); !strings.HasSuffix(cl.Run, ` rimarcho '--' '`+exe+`' mcp --tools grouped`) {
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
}

// The snippets are ASCII, so a console code page cannot garble them on the way to a file or
// the clipboard (archo mcp config --json > mcp.json on a Chinese system decodes with code
// page 936); the PowerShell lines expand nothing in the path.
func TestMCPConfigSurvivesConsolesAndShells(t *testing.T) {
	// a Chinese user name (U+5F20 U+4E09, U+674E) and an emoji, written as code points
	name, emoji := string([]rune{0x5f20, 0x4e09, ' ', 0x674e}), string(rune(0x1f600))
	exe := filepath.Join(string(filepath.Separator)+"Users", name, "Rim Archo", "O'Brien $HOME %USERPROFILE% "+emoji, "archo.exe")
	cfg := app.MCPConfigFor(exe, false)
	for _, cl := range cfg.Clients {
		for i := 0; i < len(cl.Snippet); i++ {
			if cl.Snippet[i] >= 0x80 {
				t.Fatalf("%s: non-ASCII in the snippet:\n%s", cl.Name, cl.Snippet)
			}
		}
		if !cl.JSON {
			continue
		}
		var m map[string]map[string]mcpServerEntry
		if err := json.Unmarshal([]byte(cl.Snippet), &m); err != nil {
			t.Fatal(cl.Name, err)
		}
		for _, e := range m {
			if e[app.MCPServerName].Command != exe {
				t.Fatalf("%s reads back %q", cl.Name, e[app.MCPServerName].Command)
			}
		}
	}
	if !strings.Contains(cfg.Snippet, `\u5f20\u4e09 \u674e`) || !strings.Contains(cfg.Snippet, `\ud83d\ude00`) {
		t.Fatal(cfg.Snippet)
	}
	// Codex: a TOML basic string; TOML has no surrogates, so the emoji is \U0001f600, and
	// otherwise its escapes are JSON's
	codex, _ := cfg.Client("codex")
	line := strings.Split(codex.Snippet, "\n")[1]
	if strings.Contains(line, `\ud83d`) || !strings.Contains(line, `\U0001f600`) {
		t.Fatal(line)
	}
	var back string
	asJSON := strings.ReplaceAll(strings.TrimPrefix(line, "command = "), `\U0001f600`, `\ud83d\ude00`)
	if err := json.Unmarshal([]byte(asJSON), &back); err != nil || back != exe {
		t.Fatalf("%q: %v", line, err)
	}
	// PowerShell on Windows: single quotes, a ' doubled, -- quoted so an npm .ps1 shim passes
	// it on; a POSIX shell elsewhere: single quotes, a ' as '\'' (linux-vm-a, 2026-12-10)
	want := ` rimarcho '--' '` + strings.ReplaceAll(exe, "'", "''") + `' mcp --tools grouped`
	if runtime.GOOS != "windows" {
		want = ` rimarcho '--' '` + strings.ReplaceAll(exe, "'", `'\''`) + `' mcp --tools grouped`
	}
	if app.POSIXQuote(`O'Brien $HOME`) != `'O'\''Brien $HOME'` || app.PSQuote(`O'Brien $HOME`) != `'O''Brien $HOME'` {
		t.Fatal(app.POSIXQuote(`O'Brien $HOME`), app.PSQuote(`O'Brien $HOME`))
	}
	for _, name := range []string{"claude-code", "codex"} {
		if cl, _ := cfg.Client(name); !strings.HasSuffix(cl.Run, want) {
			t.Fatal(name, cl.Run)
		}
	}
}

package app

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/buildinfo"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

// MCPServerName is the key `archo mcp config` gives RimArcho in a client's server list; the
// server reports the same name (14 §1).
const MCPServerName = "rimarcho"

// MCPClient is one AI client and how it is connected to `archo mcp` (14 §4). Where says
// where its configuration lives; Run is a command that adds the server, when the client has
// one; Snippet is what to paste, in the client's own format.
type MCPClient struct {
	Name, Title string
	Where       string
	Run         string
	Snippet     string
	// JSON: Snippet is JSON (false for Codex's TOML).
	JSON bool
}

// MCPConfig is what `archo mcp config` and Settings › tools show (14 §4): the program, why
// its path may move, the common snippet and each client.
type MCPConfig struct {
	Exe string
	// Moves is "workshop" when the program is in a Steam Workshop folder (it moves out on
	// the next start of RimArcho.exe, 17 §5.1), "dev" for a development build, else "".
	Moves   string
	Snippet string
	Clients []MCPClient
}

// MCPClientNames are the clients `archo mcp config --client` takes, in the order shown.
var MCPClientNames = []string{"claude-desktop", "claude-code", "codex", "cursor", "vscode", "cline", "roo"}

// MCPConfig builds the client configuration for this install's archo program (14 §4). It
// reads no client's file and writes nothing.
func (a *App) MCPConfig() (MCPConfig, error) {
	dir, err := a.SelfProgramDir()
	if err != nil {
		return MCPConfig{}, err
	}
	return MCPConfigFor(filepath.Join(dir, archoExe()), buildinfo.Version == "dev"), nil
}

// MCPConfigFor is MCPConfig for a given program path (tests).
func MCPConfigFor(exe string, dev bool) MCPConfig {
	c := MCPConfig{Exe: exe}
	if _, ok := selfupdate.InWorkshopFolder(filepath.Dir(exe)); ok {
		c.Moves = "workshop"
	} else if dev {
		c.Moves = "dev"
	}
	entry := mcpEntry{Command: exe, Args: []string{"mcp"}}
	typed := mcpEntry{Type: "stdio", Command: exe, Args: []string{"mcp"}}
	c.Snippet = mcpJSON(map[string]any{"mcpServers": map[string]any{MCPServerName: entry}})
	typedServers := mcpJSON(map[string]any{"mcpServers": map[string]any{MCPServerName: typed}})
	quoted := `"` + exe + `"`
	c.Clients = []MCPClient{
		{Name: "claude-desktop", Title: "Claude Desktop", JSON: true, Snippet: c.Snippet,
			Where: `Settings › Developer › Edit Config opens claude_desktop_config.json (Windows %APPDATA%\Claude\, macOS ~/Library/Application Support/Claude/, Linux ~/.config/Claude/); add the entry to its "mcpServers", then restart Claude Desktop`},
		{Name: "claude-code", Title: "Claude Code", JSON: true, Snippet: c.Snippet,
			Run:   "claude mcp add --transport stdio --scope user " + MCPServerName + " -- " + quoted + " mcp",
			Where: `or put the snippet in .mcp.json at a project's root (project scope)`},
		{Name: "codex", Title: "Codex", Snippet: codexTOML(exe),
			Run:   "codex mcp add " + MCPServerName + " -- " + quoted + " mcp",
			Where: `or add the snippet to ~/.codex/config.toml`},
		{Name: "cursor", Title: "Cursor", JSON: true, Snippet: typedServers,
			Where: `~/.cursor/mcp.json for every project, or .cursor/mcp.json in one project; key "mcpServers"`},
		{Name: "vscode", Title: "VS Code", JSON: true,
			Snippet: mcpJSON(map[string]any{"servers": map[string]any{MCPServerName: typed}}),
			Where:   `Command Palette › "MCP: Open User Configuration" (or .vscode/mcp.json in a workspace); this file's key is "servers"`},
		{Name: "cline", Title: "Cline", JSON: true, Snippet: c.Snippet,
			Where: `MCP Servers › Configure › "Configure MCP Servers" opens cline_mcp_settings.json; key "mcpServers"`},
		{Name: "roo", Title: "Roo Code", JSON: true, Snippet: c.Snippet,
			Where: `MCP › "Edit Global MCP" (mcp_settings.json), or .roo/mcp.json in a project; key "mcpServers"`},
	}
	return c
}

// Client returns the named client.
func (c MCPConfig) Client(name string) (MCPClient, bool) {
	for _, cl := range c.Clients {
		if cl.Name == name {
			return cl, true
		}
	}
	return MCPClient{}, false
}

// mcpEntry is one server entry; its fields keep this order in the snippet.
type mcpEntry struct {
	Type    string   `json:"type,omitempty"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func mcpJSON(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	_ = e.Encode(v)
	// one line for the short args list, as the clients' own examples write it
	return argsOnOneLine.ReplaceAllString(b.String(), `["mcp"]`)
}

var argsOnOneLine = regexp.MustCompile(`\[\s*"mcp"\s*\]`)

// codexTOML is Codex's table for the server. A literal string keeps Windows backslashes as
// they are; a path with an apostrophe needs a basic string with escapes instead.
func codexTOML(exe string) string {
	s := "'" + exe + "'"
	if strings.ContainsAny(exe, "'\n") {
		b, _ := json.Marshal(exe) // a JSON string is a valid TOML basic string
		s = string(b)
	}
	return "[mcp_servers." + MCPServerName + "]\ncommand = " + s + "\nargs = [\"mcp\"]\n"
}

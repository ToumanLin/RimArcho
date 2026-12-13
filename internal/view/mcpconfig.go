package view

import "github.com/ToumanLin/RimArcho/internal/app"

// GroupMCP is Settings › tools › AI clients (MCP).
const GroupMCP = "mcp"

// MCPGroup is the settings page's AI clients section (16 §2.14, 14 §4): this install's archo
// program and a button that copies the snippet connecting an AI client to `archo mcp`. The
// button copies; it runs nothing and writes no client's file. The TUI shows the command.
func MCPGroup(a *app.App) (SettingGroup, bool) {
	cfg, err := a.MCPConfig()
	if err != nil {
		return SettingGroup{}, false
	}
	item := SettingItem{Key: "mcp.config", Label: T("MCP server"), Note: cfg.Exe, NotePaths: []string{cfg.Exe},
		Hover:   T("Paste it into an AI client's MCP settings (Claude Desktop, Claude Code, Codex, Cursor, VS Code, Cline, Roo Code). RimArcho changes no client's files."),
		Actions: []SettingAction{{Label: T("Copy MCP config"), Argv: []string{"mcp", "config"}, Copy: cfg.Snippet}}}
	switch cfg.Moves {
	case "workshop":
		item.ValueNote = T("In a Steam Workshop folder: this path stops working once RimArcho moves out. Copy it after the move.")
	case "dev":
		item.ValueNote = T("Development build: the path changes with each build")
	}
	return SettingGroup{Key: GroupMCP, Title: T("AI clients (MCP)"), Attention: AttentionNone, Items: []SettingItem{item}}, true
}

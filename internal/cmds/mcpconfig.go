package cmds

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/render"
)

// `archo mcp config` (14 §4): the configuration that connects an AI client to `archo mcp`.
// Text only: it writes no client's file.
var mcpConfigCommand = &Command{Name: "mcp config", Summary: "print the MCP configuration that connects an AI client (Claude Desktop, Claude Code, Codex, Cursor, VS Code, Cline, Roo Code) to this archo",
	Flags: []Flag{
		{Name: "client", Value: strings.Join(app.MCPClientNames, "|"), Help: "show only this client"},
		{Name: "json", Help: "print only the snippet to paste (Codex: its TOML)"},
	},
	MaxArgs: 0}

func init() {
	mcpConfigCommand.Run = mcpConfigCmd
	register(mcpConfigCommand)
}

// MCPConfigOffline reports whether argv is `archo mcp config`, which needs no data folder:
// the surface runs it without opening one, like the version command.
func MCPConfigOffline(argv []string) bool {
	return len(argv) >= 2 && argv[0] == "mcp" && argv[1] == "config"
}

func mcpConfigCmd(c *Ctx, a *Args) (*render.Doc, error) {
	cfg, err := c.App.MCPConfig()
	if err != nil {
		return nil, err
	}
	clients := cfg.Clients
	if name := a.Str("client"); name != "" {
		cl, ok := cfg.Client(name)
		if !ok {
			return nil, &UsageError{Msg: fmt.Sprintf("unknown client %q; one of %s", name, strings.Join(app.MCPClientNames, ", ")), Cmd: mcpConfigCommand}
		}
		clients = []app.MCPClient{cl}
	}
	if a.Bool("json") {
		if len(clients) == 1 {
			return &render.Doc{Raw: clients[0].Snippet}, nil
		}
		return &render.Doc{Raw: cfg.Snippet}, nil
	}
	return &render.Doc{Raw: MCPConfigText(cfg, clients)}, nil
}

// MCPConfigText is the command's text: the program, a note when its path will move, the
// snippet, then each client's place and its own snippet when it differs.
func MCPConfigText(cfg app.MCPConfig, clients []app.MCPClient) string {
	var b strings.Builder
	b.WriteString("MCP configuration for RimArcho\n")
	b.WriteString("program: " + cfg.Exe + "\n")
	if n := MCPMovesNote(cfg.Moves); n != "" {
		b.WriteString("warning: " + n + "\n")
	}
	if len(clients) > 1 {
		b.WriteString("\n" + cfg.Snippet)
	}
	for _, cl := range clients {
		b.WriteString("\n" + cl.Title + ":\n")
		if cl.Run != "" {
			b.WriteString("  " + runLabel() + ": " + cl.Run + "\n")
		}
		b.WriteString("  " + cl.Where + "\n")
		if len(clients) == 1 || cl.Snippet != cfg.Snippet {
			b.WriteString(indent(cl.Snippet, "    "))
		}
	}
	b.WriteString("\nRimArcho writes none of these files. The client gets three tools that find and run all the others by name. To list every tool instead, give the server the arguments mcp --tools all (Claude Code loads listed tools only when it needs them, so there it costs little); mcp alone lists the core ones (14 §3).\n")
	return b.String()
}

// runLabel names the terminal a client's command is for (app.ShellQuote quotes it for that one).
func runLabel() string {
	if runtime.GOOS == "windows" {
		return "run in PowerShell"
	}
	return "run in a terminal"
}

// MCPMovesNote says why the program's path will change, for a Workshop copy or a
// development build; "" otherwise.
func MCPMovesNote(moves string) string {
	switch moves {
	case "workshop":
		return "this archo is in a Steam Workshop folder; RimArcho moves out of it the next time RimArcho.exe starts, and this path stops working. Start RimArcho.exe first, then run archo mcp config again from the new folder"
	case "dev":
		return "this is a development build; the path changes with each build"
	}
	return ""
}

func indent(s, pre string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = pre + l
	}
	return strings.Join(lines, "\n") + "\n"
}

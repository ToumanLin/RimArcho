package cmds_test

import (
	"encoding/json"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// `archo mcp config` (14 §4) prints this program's client configuration, one client with
// --client, the bare snippet with --json, and writes nothing.
func TestMCPConfigCommand(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.App.SelfProgram = filepath.Join(e.Root, "program")
	exe := filepath.Join(e.App.SelfProgram, "archo")
	files := func() (n int) {
		filepath.WalkDir(e.Root, func(string, fs.DirEntry, error) error { n++; return nil })
		return n
	}
	before := files()

	out := e.MustRun("mcp", "config")
	for _, want := range []string{"program: " + exe, "Claude Desktop:", "Claude Code:", "Codex:", "Cursor:", "VS Code:", "Cline:", "Roo Code:", "claude mcp add", "codex mcp add", "RimArcho writes none of these files"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}

	var snippet map[string]map[string]struct {
		Command string
		Args    []string
	}
	raw := e.MustRun("mcp", "config", "--json")
	if err := json.Unmarshal([]byte(raw), &snippet); err != nil {
		t.Fatal(err, raw)
	}
	if s := snippet["mcpServers"]["rimarcho"]; !strings.HasPrefix(s.Command, exe) || strings.Join(s.Args, " ") != "mcp --tools grouped" {
		t.Fatalf("%+v", s)
	}

	one := e.MustRun("mcp", "config", "--client", "cursor")
	if !strings.Contains(one, "Cursor:") || strings.Contains(one, "Codex:") || !strings.Contains(one, `"type": "stdio"`) {
		t.Fatal(one)
	}
	if toml := e.MustRun("mcp", "config", "--client", "codex", "--json"); !strings.HasPrefix(toml, "[mcp_servers.rimarcho]\n") {
		t.Fatal(toml)
	}
	if out, code := e.Run("mcp", "config", "--client", "notepad"); code != 2 || !strings.Contains(out, "claude-desktop") {
		t.Fatal(code, out)
	}
	if after := files(); after != before {
		t.Fatalf("mcp config wrote files: %d before, %d after", before, after)
	}
}

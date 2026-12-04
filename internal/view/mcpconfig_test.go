package view_test

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Settings › tools has the MCP client configuration (16 §2.14, 14 §4): a button that copies
// the snippet and runs nothing; the TUI shows `archo mcp config` from its argv.
func TestSettingsCopiesTheMCPConfig(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.App.SelfProgram = filepath.Join(e.Root, "program")
	for _, g := range view.SettingsPage(e.App, nil) {
		if g.Key != view.GroupTools && len(g.Sections) == 0 {
			continue
		}
		for _, s := range g.Sections {
			if s.Key != view.GroupMCP {
				continue
			}
			it := s.Items[0]
			a := it.Actions[0]
			var m map[string]map[string]struct{ Command string }
			if err := json.Unmarshal([]byte(a.Copy), &m); err != nil {
				t.Fatal(err, a.Copy)
			}
			if filepath.Dir(m["mcpServers"]["rimarcho"].Command) != e.App.SelfProgram || it.Note != m["mcpServers"]["rimarcho"].Command {
				t.Fatalf("%+v", it)
			}
			if !slices.Equal(a.Argv, []string{"mcp", "config"}) || a.Task != "" || view.SettingCommand(a.Argv) == nil {
				t.Fatalf("the button copies; it is no settings command: %+v", a)
			}
			if it.ValueNote == "" {
				t.Fatal("a test binary is a development build; the row says its path moves")
			}
			return
		}
	}
	t.Fatal("no MCP section in Settings")
}

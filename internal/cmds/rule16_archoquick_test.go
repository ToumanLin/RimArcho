package cmds_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §7.1 "Quick buttons", §2.14: ui.archo.quick holds Archo's quick buttons in order:
// known actions, each once, at most six, "none" for no buttons; the default is sort, rescan,
// check again, undo and problems, none of which writes a game file; anything else is refused
// and leaves the setting as it was. ui.archo.side is on by default.
func TestRule16ArchoQuickSetting(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	if got := cmds.QuickActionList(e.App); !slices.Equal(got, []string{"sort", "rescan", "analyze", "undo", "problems"}) {
		t.Errorf("default quick buttons = %v", got)
	}
	for _, id := range cmds.QuickActionList(e.App) {
		if slices.Contains(cmds.QuickWriteActions, id) {
			t.Errorf("the default holds %s, which writes game files", id)
		}
	}
	if got := cmds.Setting(e.App, "ui.archo.side"); got != "on" {
		t.Errorf("ui.archo.side defaults to %q", got)
	}
	e.MustRun("config", "set", "ui.archo.quick", " undo,sort ,save")
	if got := cmds.QuickActionList(e.App); !slices.Equal(got, []string{"undo", "sort", "save"}) {
		t.Errorf("after setting undo,sort,save: %v", got)
	}
	for _, bad := range []string{"sort,sort", "sort,delete", "", "sort,rescan,analyze,undo,problems,export,save"} {
		if out, code := cmds.ExecuteContext(context.Background(), e.App, []string{"config", "set", "ui.archo.quick", bad}); code == cmds.ExitOK {
			t.Errorf("config set ui.archo.quick %q was taken\n%s", bad, out)
		}
	}
	if got := cmds.QuickActionList(e.App); !slices.Equal(got, []string{"undo", "sort", "save"}) {
		t.Errorf("a refused value changed the buttons: %v", got)
	}
	e.MustRun("config", "set", "ui.archo.quick", "none")
	if got := cmds.QuickActionList(e.App); len(got) != 0 {
		t.Errorf("none leaves %v", got)
	}
}

// 16 §7.1 "Quick buttons": save and launch write game files, so only the player adds them to
// Archo's quick buttons: an agent (MCP) adding one is refused and nothing is stored; one the
// player added may stay when an agent reorders the rest.
func TestRule16ArchoQuickWritesOnlyByThePlayer(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mcp := cmds.ForMCP(context.Background())
	for _, id := range cmds.QuickWriteActions {
		out, code := cmds.ExecuteContext(mcp, e.App, []string{"config", "set", "ui.archo.quick", "sort," + id})
		if code != cmds.ExitError || !strings.Contains(out, "only the player") || slices.Contains(cmds.QuickActionList(e.App), id) {
			t.Errorf("MCP added %s: exit %d\n%s", id, code, out)
		}
	}
	if out, code := cmds.ExecuteContext(mcp, e.App, []string{"config", "set", "ui.archo.quick", "rescan,sort"}); code != cmds.ExitOK {
		t.Errorf("MCP may pick buttons that write nothing: exit %d\n%s", code, out)
	}
	e.MustRun("config", "set", "ui.archo.quick", "sort,save")
	if out, code := cmds.ExecuteContext(mcp, e.App, []string{"config", "set", "ui.archo.quick", "save,sort"}); code != cmds.ExitOK || !slices.Equal(cmds.QuickActionList(e.App), []string{"save", "sort"}) {
		t.Errorf("MCP reordering a save the player added: exit %d\n%s", code, out)
	}
}

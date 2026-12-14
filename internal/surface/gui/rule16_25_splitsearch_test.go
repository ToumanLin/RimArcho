//go:build windows || cgo

package gui

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule1625SearchScopeSetting: the list editor's search switch, Shared | 1 | 2 (Disabled, Enabled)
// (16 §2.5, GitHub #81 item 2), is remembered as window state (ui.gui.search, as the column
// widths are): both (Shared) by default and for anything else stored; the window starts in the stored
// scope (Start.Search). It is no config key, so the settings that `archo status` and MCP list
// stay within 40 lines (I5). alt+/ goes round the three and is in the window's key help only;
// the command panel has it on the editor.
func TestRule1625SearchScopeSetting(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	w := newAPI(e.App)
	t.Cleanup(w.Close)
	if got := w.Init().Search; got != "both" {
		t.Fatalf("Start.Search by default: %q, want both", got)
	}
	for _, v := range []string{"enabled", "disabled"} {
		if err := w.SetSetting(SearchScopeKey, v); err != nil {
			t.Fatalf("the switch's SetSetting: %v", err)
		}
		if got := w.Init().Search; got != v {
			t.Fatalf("Start.Search after choosing %s: %q", v, got)
		}
	}
	w2 := newAPI(e.App)
	t.Cleanup(w2.Close)
	if got := w2.Init().Search; got != "disabled" {
		t.Fatalf("a new window: %q, want the stored disabled", got)
	}
	if err := w.SetSetting(SearchScopeKey, "separate"); err != nil {
		t.Fatal(err)
	}
	if got := w.Init().Search; got != "both" {
		t.Fatalf("an unknown stored value: %q, want both", got)
	}
	if slices.Contains(cmds.SettingKeys(), "ui.search") || slices.Contains(cmds.SettingKeys(), SearchScopeKey) {
		t.Error("the search switch is a config key; `archo status` lists every one")
	}
	help := ""
	for _, r := range view.KeyHelp(view.EditorPage, false) {
		help += r.Keys + "\t" + r.What + "\n"
	}
	if !strings.Contains(help, "alt+/\t") {
		t.Errorf("the editor's key help has no alt+/:\n%s", help)
	}
	for _, r := range view.KeyHelp(view.EditorPage, true) {
		if r.Keys == "alt+/" {
			t.Error("the terminal's key help lists alt+/, a window key")
		}
	}
	if !strings.Contains(strings.Join(view.PageCommands(view.EditorPage), " "), "search-split") {
		t.Error("the editor's command panel does not offer search-split")
	}
}

// TestRule1625SplitSearch: one search; Both filters Disabled and Enabled as before, Enabled or
// Disabled filters that list only and the other shows every row; the switch, alt+/ and the
// command panel set it, stored as ui.gui.search; a list the search stops filtering returns as
// a cleared search does (#81 item 3): testdata/rule16_25-split-search.mjs.
func TestRule1625SplitSearch(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	suite := "testdata/rule16_25-split-search.mjs"
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", suite)).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", suite, err, out)
	}
}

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

// TestRule1625SearchModeSetting: the list editor's search switch, Together | Separate (16 §2.5,
// GitHub #81 item 2), is remembered as window state (ui.gui.search, as the column widths
// are): together by default and for anything else stored, separate once chosen; the window
// starts in the stored mode (Start.Search). It is no config key, so the settings that
// `archo status` and MCP list stay within 40 lines (I5). alt+/ switches it and is in the
// window's key help only; the command panel has it on the editor.
func TestRule1625SearchModeSetting(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	w := newAPI(e.App)
	t.Cleanup(w.Close)
	if got := w.Init().Search; got != "together" {
		t.Fatalf("Start.Search by default: %q, want together", got)
	}
	if err := w.SetSetting(SearchModeKey, "separate"); err != nil {
		t.Fatalf("the switch's SetSetting: %v", err)
	}
	if got := w.Init().Search; got != "separate" {
		t.Fatalf("Start.Search after choosing separate: %q", got)
	}
	w2 := newAPI(e.App)
	t.Cleanup(w2.Close)
	if got := w2.Init().Search; got != "separate" {
		t.Fatalf("a new window: %q, want the stored separate", got)
	}
	if err := w.SetSetting(SearchModeKey, "both"); err != nil {
		t.Fatal(err)
	}
	if got := w.Init().Search; got != "together" {
		t.Fatalf("an unknown stored value: %q, want together", got)
	}
	if slices.Contains(cmds.SettingKeys(), "ui.search") || slices.Contains(cmds.SettingKeys(), SearchModeKey) {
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

// TestRule1625SplitSearch: Together keeps one query for Not enabled and Enabled; Separate
// keeps one each, the bar following the focused list and swapping its text, chips and the
// #81 return per list; opening another list forgets both: testdata/rule16_25-split-search.mjs.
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

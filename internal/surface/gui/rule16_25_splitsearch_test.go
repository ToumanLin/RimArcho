//go:build windows || cgo

package gui

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule1625SearchModeSetting: the list editor's search switch, Together | Separate (16 §2.5,
// GitHub #81 item 2), is remembered as ui.search: together by default, separate once chosen
// (the switch writes it with config set, which the window may run), other values refused;
// the window starts in the stored mode (Start.Search). alt+/ switches it and is in the
// window's key help; the command panel has it on the editor.
func TestRule1625SearchModeSetting(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	w := newAPI(e.App)
	t.Cleanup(w.Close)
	if got := w.Init().Search; got != "together" {
		t.Fatalf("Start.Search by default: %q, want together", got)
	}
	if _, err := w.ApplySetting([]string{"config", "set", "ui.search", "{}"}, "separate"); err != nil {
		t.Fatalf("the switch's config set: %v", err)
	}
	if got := w.Init().Search; got != "separate" {
		t.Fatalf("Start.Search after choosing separate: %q", got)
	}
	if _, code := e.Run("config", "set", "ui.search", "both"); code != cmds.ExitUsage {
		t.Fatalf("an unknown mode: exit %d, want usage", code)
	}
	if got := cmds.Setting(e.App, "ui.search"); got != "separate" {
		t.Fatalf("a refused value changed the choice: %q", got)
	}
	if c, _ := cmds.Find([]string{"config", "set"}); c == nil || !strings.Contains(c.Summary, "ui.search: together|separate") {
		t.Fatal("config set's help does not name ui.search")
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

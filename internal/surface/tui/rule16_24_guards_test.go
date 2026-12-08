package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.4 (TUI): on Can it run every item with an ID has W (report it); A starts the check,
// c opens the updates, l asks which log to analyse.
func TestRule1624TUINeedKeys(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "@")
	m.prob.reading, m.analyzing = false, false
	m.setNeeds(&view.Needs{Count: 1, Items: []view.Need{
		{ID: "a", Section: view.SectionBefore, Text: "Alpha should load after Harmony", Counted: true, Status: view.StatusWarn},
	}})
	if len(m.prob.items) != 1 {
		t.Fatalf("items %d", len(m.prob.items))
	}
	hasW := false
	for _, k := range m.prob.items[0].keys {
		hasW = hasW || k.key == "W"
	}
	if !hasW {
		t.Fatal("the item has no W (report it)")
	}
	m.needsKey("l")
	if m.panel == nil && m.status != T("no Player.log found") {
		t.Fatalf("l chose no log: status %q", m.status)
	}
	m.panel = nil
	m.needsKey("c")
	if m.tab != tabChanges {
		t.Fatalf("c: tab %d", m.tab)
	}
	m.tab = tabProblems
	m.status = ""
	m.needsKey("ctrl+z")
	if m.status == "" {
		t.Fatal("ctrl+z undid nothing on Can it run")
	}
	m.prob.reading, m.analyzing = false, false
	if m.needsKey("A"); !m.analyzing {
		t.Fatal("A started no check")
	}
}

// 16 §2.4 (TUI): the last save is one status line under its title (the last loaded save, or
// the save or colony chosen on Saves): name, verdict, its rows and how many more; the TUI has
// no shared-log source chip.
func TestRule1624TUILastSaveLineAndNoCorpusChip(t *testing.T) {
	l := lastSaveLine(&view.LastSaveView{Title: "the save you chose", Name: "Later", Verdict: "will lose content", Lines: []string{"a", "b"}, More: 3, Command: "saves show s1"})
	if want := "the save you chose  Later" + T(": ") + "will lose content (a; b; " + Tf("and %d more", 3) + ")  archo saves show s1"; l != want {
		t.Fatalf("line %q\nwant %q", l, want)
	}
	if lastSaveLine(nil) != "" {
		t.Fatal("no save: a line")
	}
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "@")
	m.prob.reading, m.analyzing = false, false
	m.setNeeds(&view.Needs{Corpus: &view.CorpusChip{Week: "W47", Game: "1.6", Tip: "tip"}})
	if s := ansi.Strip(m.View()); strings.Contains(s, "shared logs W47") {
		t.Fatalf("the TUI shows the corpus chip:\n%s", s)
	}
}

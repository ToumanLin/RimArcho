package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// 16 §3.1 "Base state" (TUI): in the technical pages esc closes the whole stack and backspace
// goes back one level; 16 §3.2: their place shows on the context row, not the status line.
func TestRule163TUITechnicalPages(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	cursorOn(t, m, "Alpha")
	ref := m.st.Ix.Ref(m.current().id)
	m.openInspect([]string{"mod", ref})
	m.openInspect([]string{"rule", "list"})
	m.openInspect([]string{"changes", ref})
	if m.positionText(160) != "" {
		t.Fatal("the technical pages' place is on the status line")
	}
	if out := screen(m); !strings.Contains(out, "technical pages") {
		t.Fatalf("no place on the context row:\n%s", out)
	}
	pressKey(m, tea.KeyBackspace)
	if m.insp == nil || strings.Join(m.insp.argv, " ") != "rule list" {
		t.Fatalf("backspace: %v", m.insp)
	}
	press(m, "esc")
	if m.insp != nil || len(m.inspHist) != 0 {
		t.Fatalf("esc left %d pages", len(m.inspHist))
	}
}

// 16 §3.3 (TUI): the wheel scrolls the details wherever the pointer is and never moves the
// list cursor or the focus; the description shows 12 lines until the details are focused or
// scrolled; a PgDn pressed before the details load is kept until they are there.
func TestRule163TUIWheelAndDescription(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	cursorOn(t, m, "Alpha")
	cur, focus := m.col().cursor, m.focus
	if m.descMax() != 12 {
		t.Fatalf("description lines at first: %d", m.descMax())
	}
	m.update(tea.MouseMsg{X: 5, Y: 8, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if m.detailOff == 0 || m.col().cursor != cur || m.focus != focus || m.detailFocus {
		t.Fatalf("wheel over the list: detail %d, cursor %d→%d, focus %d→%d", m.detailOff, cur, m.col().cursor, focus, m.focus)
	}
	if m.descMax() != 0 {
		t.Fatal("a scrolled description is still cut")
	}
	m.detailOff = 0
	press(m, "4")
	if m.descMax() != 0 {
		t.Fatal("a focused description is still cut")
	}
	m.dd = nil // the details are still on their way
	pressKey(m, tea.KeyPgDown)
	want := m.detailOff
	if want == 0 {
		t.Fatal("PgDn did not scroll")
	}
	m.detailLines(60, 20)
	if m.detailOff != want {
		t.Fatalf("PgDn before the details loaded was lost: %d, want %d", m.detailOff, want)
	}
}

// 16 §3.4 (TUI): with a selection the hint says that another area clears it.
func TestRule163TUISelectionHint(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "2")
	press(m, "v")
	pairs, _ := m.hintPairs()
	found := false
	for _, p := range pairs {
		if p[0] == "←→" && strings.Contains(p[1], "clears") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no ←→ warning in %v", pairs)
	}
}

// 16 §3.5 (TUI): an m right after space moves the Mods space placed; after another key it
// is the cursor's own m again.
func TestRule163TUISpaceThenM(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	cursorOn(t, m, "Beta")
	id := m.current().id
	press(m, "space")
	press(m, "m")
	if m.pos == nil || m.pos.from != cActive || len(m.pos.ids) != 1 || m.pos.ids[0] != id {
		t.Fatalf("m after space: %+v", m.pos)
	}
	press(m, "esc")
	press(m, "1") // the Disabled list: its one Mod left
	press(m, "home")
	press(m, "space")
	press(m, "down")
	press(m, "m")
	if m.pos != nil && m.pos.from == cActive {
		t.Fatalf("m after another key still moved the placed Mods: %+v", m.pos)
	}
}

// 16 §3.6 (TUI): staged objects enabled together with m leave Staging, and one u puts them
// all back: one undo step.
func TestRule163TUIStagedEnableOneUndo(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	cursorOn(t, m, "Alpha")
	press(m, "v")
	cursorOn(t, m, "Harmony")
	press(m, "v")
	press(m, "t")
	if n := len(m.cols[cStaging].items); n != 2 {
		t.Fatalf("staged %d", n)
	}
	press(m, "3")
	m.update(tea.KeyMsg{Type: tea.KeyCtrlA})
	press(m, "m")
	if m.pos == nil {
		t.Fatal("m opened no position input")
	}
	press(m, "enter")
	if n := len(m.cols[cStaging].items); n != 0 {
		t.Fatalf("still staged after m: %d", n)
	}
	if got := activeNames(t, e); !strings.Contains(got, "Alpha") || !strings.Contains(got, "Harmony") {
		t.Fatalf("not enabled: %s", got)
	}
	press(m, "u")
	if n := len(m.cols[cStaging].items); n != 2 {
		t.Fatalf("one u put back %d of 2", n)
	}
}

// 16 §3.7 (TUI): with a search the list headings count "shown / all".
func TestRule163TUISearchHeading(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "2")
	press(m, "/")
	typeIn(m, "Alpha")
	press(m, "enter")
	c := &m.cols[cActive]
	want := fmt.Sprintf("Enabled %d / %d", len(c.view), len(c.items))
	if len(c.view) == len(c.items) {
		t.Fatalf("the search hid nothing: %d", len(c.view))
	}
	if got := ansi.Strip(m.columnTitle(c, true, 60)); !strings.Contains(got, want) {
		t.Fatalf("heading %q, want %q", got, want)
	}
}

// 16 §3.8 (TUI): tag names never show in list rows; with the tags row open it takes the
// status line.
func TestRule163TUITagsNotInRows(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	e.MustRun("tag", "add", "pkg:tester.a", "zebratag")
	m := direct(t, e, 160, 40)
	m.reload()
	cursorOn(t, m, "Alpha")
	if !strings.Contains(strings.Join(m.current().tags, ","), "zebratag") {
		t.Fatalf("Alpha has no tag: %v", m.current().tags)
	}
	c := m.col()
	for _, wrap := range []bool{false, true} {
		for _, l := range m.drawRowLines(c, c.cursor, true, 60, wrap) {
			if strings.Contains(ansi.Strip(l), "zebratag") {
				t.Fatalf("a tag name in a row: %q", ansi.Strip(l))
			}
		}
	}
	press(m, "g")
	if got, want := ansi.Strip(m.statusLine()), ansi.Strip(m.tagBarLine(m.w)); got != want {
		t.Fatalf("status line %q, want the tags row %q", got, want)
	}
}

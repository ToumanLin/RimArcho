package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// rule162W2Updates is the TUI on Updates after Alpha (Workshop 1001, in the current list)
// changed: Defs/Old.xml removed, Defs/Keep.xml grown, 301 textures added.
func rule162W2Updates(t *testing.T) *model {
	t.Helper()
	e := fixtureFiles(t)
	alpha := filepath.Join(e.Workshop, "1001")
	e.WriteFile(filepath.Join(alpha, "Defs", "Old.xml"), "<Defs/>")
	e.WriteFile(filepath.Join(alpha, "Defs", "Keep.xml"), "<Defs/>")
	e.MustRun("scan")
	e.Advance(3600e9)
	if err := os.Remove(filepath.Join(alpha, "Defs", "Old.xml")); err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(alpha, "Defs", "Keep.xml"), "<Defs><!-- longer --></Defs>")
	for i := 0; i < 301; i++ {
		e.WriteFile(filepath.Join(alpha, "Textures", fmt.Sprintf("t%03d.png", i)), "png")
	}
	e.MustRun("scan")
	m := direct(t, e, 160, 60)
	press(m, "c")
	if m.tab != tabChanges {
		t.Fatalf("c: tab %d", m.tab)
	}
	return m
}

// rule162W2RowAt is the index of the first row whose text holds s (-1 none).
func rule162W2RowAt(m *model, s string) int {
	for i, r := range m.chg.rows {
		if strings.Contains(r.text, s) {
			return i
		}
	}
	return -1
}

// TestRule162W2TUIUpdatesLists: the TUI's Updates has three lists, 1 Sources, 2 waiting for
// you to update and 3 already updated, whose number keys go to them; already updated has
// the GUI's scope row (the list, since when, a every mod); U is in the hints only when more
// than one update is waiting (16 §2.9 Updates entry and TUI).
func TestRule162W2TUIUpdatesLists(t *testing.T) {
	t.Parallel()
	m := rule162W2Updates(t)
	for k, head := range map[string]string{"1": "1 sources", "2": "2 waiting for you to update", "3": "3 already updated"} {
		at := rule162W2RowAt(m, head)
		if at < 0 || m.chg.rows[at].kind != chHead {
			t.Fatalf("no heading %q:\n%s", head, chText(m))
		}
		press(m, k)
		if m.chg.cursor != at {
			t.Fatalf("%s: cursor %d, heading at %d", k, m.chg.cursor, at)
		}
	}
	scope := -1
	for i, r := range m.chg.rows {
		if r.kind == chScope {
			scope = i
		}
	}
	if scope < 0 || !strings.Contains(m.chg.rows[scope].text, "default") || !strings.Contains(m.chg.rows[scope].text, "\x00a\x00every mod") {
		t.Fatalf("scope row:\n%q", chText(m))
	}
	// U only with more than one update waiting
	for n, want := range map[int]bool{0: false, 1: false, 2: true} {
		m.chg.subscriptions.Pending = nil
		for i := 0; i < n; i++ {
			m.chg.subscriptions.Pending = append(m.chg.subscriptions.Pending, view.PendingUpdate{ID: fmt.Sprint("p", i), Ref: fmt.Sprint("#p", i), Name: fmt.Sprint("P", i), Kind: "git"})
		}
		m.chg.relayout()
		if got := strings.Contains(m.hintLine(), "U "); got != want {
			t.Fatalf("%d waiting: U in the hints %v: %s", n, got, m.hintLine())
		}
	}
}

// TestRule162W2TUIChangesKeys: on already updated, enter expands or collapses a row (its
// grouped summary and facts); i shows the raw files with + added, ~ changed, - removed and
// size deltas, up to 300 rows; a switches between the list and all Mods; TUI Tab goes on to
// the next Mod library page (16 §2.9 Changes keys).
func TestRule162W2TUIChangesKeys(t *testing.T) {
	t.Parallel()
	m := rule162W2Updates(t)
	at := -1
	for i, r := range m.chg.rows {
		if r.kind == chMod && strings.Contains(r.text, "Alpha") {
			at = i
		}
	}
	if at < 0 {
		t.Fatalf("no Alpha row:\n%s", chText(m))
	}
	m.chg.cursor = at
	n := len(m.chg.rows)
	press(m, "enter")
	if len(m.chg.rows) <= n || !strings.Contains(m.chg.rows[at+1].text, "Defs") {
		t.Fatalf("enter did not expand Alpha:\n%s", chText(m))
	}
	press(m, "i")
	text := chText(m)
	for _, want := range []string{"+ Textures/t000.png  3 B", "~ Defs/Keep.xml  +", "- Defs/Old.xml", "… 3 more"} {
		if !strings.Contains(text, want) {
			t.Fatalf("raw files miss %q:\n%s", want, text)
		}
	}
	if files := strings.Count(text, "Textures/t"); files > 300 {
		t.Fatalf("%d raw file rows, want at most 300", files)
	}
	press(m, "i")
	press(m, "enter")
	if len(m.chg.rows) != n {
		t.Fatalf("enter again did not collapse: %d rows, was %d", len(m.chg.rows), n)
	}
	press(m, "a")
	if !m.chg.library || !strings.Contains(fmt.Sprint(m.changesPairs()), "[a the current ") {
		t.Fatalf("a: library %v, keys %v", m.chg.library, m.changesPairs())
	}
	press(m, "a")
	if m.chg.library {
		t.Fatal("a again did not return to the list")
	}
	m.update(tea.KeyMsg{Type: tea.KeyShiftTab})
	if m.tab != tabLibrary {
		t.Fatalf("shift+tab: tab %d, want All mods", m.tab)
	}
}

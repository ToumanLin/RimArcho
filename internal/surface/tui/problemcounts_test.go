package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// 16 §10: an edit key draws its frame without reading Can it run again; the reload runs off
// the screen goroutine and holds the items for the new change key. A reload that a newer
// edit overtook is dropped, and the next update reads again.
func TestEditLeavesProblemReloadToWorker(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	m.focus = cActive
	before := m.prob.countsKey
	if !m.prob.loaded || before != m.app.Store.ChangeKey() {
		t.Fatal("the first frame holds no problems")
	}
	space := tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	_, first := m.update(space)
	key := m.app.Store.ChangeKey()
	if key == before {
		t.Fatal("space changed nothing")
	}
	if m.prob.countsKey != before || m.prob.countsReading != key {
		t.Fatalf("the edit's frame read the problems: held %q reading %q, now %q", m.prob.countsKey, m.prob.countsReading, key)
	}
	// A second edit before the first reload lands: the first is dropped.
	_, second := m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")})
	if m.app.Store.ChangeKey() == key {
		t.Fatal("u changed nothing")
	}
	drain(m, first)
	if m.prob.countsKey == key {
		t.Fatal("an overtaken reload was held")
	}
	drain(m, second)
	if m.prob.countsKey != m.app.Store.ChangeKey() || m.prob.countsReading != "" {
		t.Fatalf("the reload did not land: held %q reading %q, now %q", m.prob.countsKey, m.prob.countsReading, m.app.Store.ChangeKey())
	}
}

package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// 16 §8.5: page history and the mouse side buttons are GUI-only; the TUI ignores the side
// buttons: pressing them anywhere on the nav row or the lists switches no page and moves no
// cursor.
func TestRule168TUIIgnoresSideButtons(t *testing.T) {
	e, _ := fixture(t)
	m := direct(t, e, 120, 30)
	tab, before := m.tab, m.View()
	for _, b := range []tea.MouseButton{tea.MouseButtonBackward, tea.MouseButtonForward} {
		for y := 0; y < 12; y++ {
			for x := 0; x < 120; x += 2 {
				m.update(tea.MouseMsg{X: x, Y: y, Button: b, Action: tea.MouseActionPress})
				m.update(tea.MouseMsg{X: x, Y: y, Button: b, Action: tea.MouseActionRelease})
			}
		}
	}
	if m.tab != tab || m.View() != before {
		t.Fatalf("a side button changed the screen (tab %d -> %d)", tab, m.tab)
	}
}

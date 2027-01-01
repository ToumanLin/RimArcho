package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// 16 §8.9: in the terminal the player looks at a check while Can it run is open (a terminal
// does not say whether its window has the focus).
func TestRule16CheckLookedAtInCanItRun(t *testing.T) {
	e, _ := fixture(t)
	m := direct(t, e, 160, 46)
	for _, tab := range []struct {
		tab  int
		want bool
	}{{tabProblems, true}, {tabList, false}, {tabProblems, true}} {
		m.tab = tab.tab
		m.update(tea.WindowSizeMsg{Width: 160, Height: 46})
		if got := m.app.Pace.Looking(); got != tab.want {
			t.Errorf("tab %d: looked at %v, want %v", tab.tab, got, tab.want)
		}
	}
}

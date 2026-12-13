package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// 16 §2.5 "History": H opens the steps and versions picker with now selected; Enter on a
// saved version checks it out at once, with no question, and u restores the list before.
func TestRule1625W3TUIVersionCheckoutAtOnce(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	saved := activeNames(t, e)
	press(m, "1")
	press(m, "home")
	press(m, "space") // enable a Mod: the list differs from the saved version
	changed := activeNames(t, e)
	if changed == saved {
		t.Fatal("space did nothing")
	}
	press(m, "H")
	if m.panel == nil || !strings.HasPrefix(m.panel.choices[m.panel.choice], T("Now")) {
		t.Fatalf("H: now is not selected: %+v", m.panel)
	}
	at := -1
	for i, c := range m.panel.choices {
		if strings.HasPrefix(c, T("Saved versions")) {
			at = i
			break
		}
	}
	if at < 0 {
		t.Fatalf("no saved version in %q", m.panel.choices)
	}
	m.panel.choice = at
	pressKey(m, tea.KeyEnter)
	if m.panel != nil || activeNames(t, e) != saved {
		t.Fatalf("enter on the version: panel %v, list %s, want %s", m.panel != nil, activeNames(t, e), saved)
	}
	press(m, "u")
	if got := activeNames(t, e); got != changed {
		t.Fatalf("u after the checkout: %s, want %s", got, changed)
	}
	press(m, "H") // the checkout is now a redo step above now
	if m.panel == nil || m.panel.choice == 0 || !strings.HasPrefix(m.panel.choices[m.panel.choice], T("Now")) {
		t.Fatalf("H with a redo step: now is not selected: %+v", m.panel)
	}
}

// 16 §2.5 "Four areas", "History": in the TUI, empty Staging leaves column 3 to this plan's
// history; Staging with entries takes the column and history is reached with H. The spec's
// "above history" is stale: the code shows one or the other.
func TestRule1625W3TUIStagingOrHistory(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 40)
	press(m, "1")
	press(m, "home")
	press(m, "space") // a step: history has more than now
	if len(m.cols[cStaging].items) != 0 || !m.historyShown() {
		t.Fatalf("empty Staging: history shown %v (hist %d)", m.historyShown(), len(m.hist))
	}
	press(m, "2")
	press(m, "home")
	press(m, "down")
	press(m, "t")
	if len(m.cols[cStaging].items) != 1 || m.historyShown() {
		t.Fatalf("Staging %d entries, history shown %v", len(m.cols[cStaging].items), m.historyShown())
	}
}

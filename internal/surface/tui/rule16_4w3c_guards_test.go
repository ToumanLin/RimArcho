package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §6 "Confirm actions that RimArcho cannot undo": in the TUI an action with a confirmation
// is armed by its first press, which only says (as a failure line) what the second press does;
// the same key again runs it; any other key cancels and says cancelled.
func TestRule164W3CTUIPressTwice(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	m := direct(t, e, 120, 30)
	m.tab = tabProblems
	act := view.Action{Kind: "rule164w3c-kind", Key: "R", Label: "repair", Confirm: "press R again: repair the links"}
	ran := 0
	arm := func() {
		m.actionKey(act, "an item").run(m)
		if m.armed == nil || m.status != act.Confirm || m.sayKind != sayFail {
			t.Fatalf("first press: armed %v, status %q (kind %d), want the confirmation as a failure line", m.armed != nil, m.status, m.sayKind)
		}
		m.armed.run = func(*model) tea.Cmd { ran++; return nil } // the action itself is not under test
	}
	arm()
	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("R")})
	if ran != 1 || m.armed != nil {
		t.Fatalf("the same key again: ran %d, still armed %v", ran, m.armed != nil)
	}
	arm()
	m.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if ran != 1 || m.armed != nil || m.status != T("cancelled") {
		t.Fatalf("another key: ran %d, armed %v, status %q", ran, m.armed != nil, m.status)
	}
}

package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// BenchmarkSettingsPanelKey: one ↓ in the settings text panel and the redraw after it. Each
// used to wrap and humanize the whole panel twice (~17 ms on a 7950X, 12-15); panelText now
// keeps its lines until the text, the width or the state changes. Fresh is that old cost.
func BenchmarkSettingsPanelKey(b *testing.B) {
	e := fixtureFiles(b)
	e.MustRun("scan")
	if err := e.App.Store.SetMeta("cfg:feedback.timings", "always"); err != nil {
		b.Fatal(err)
	}
	m := New(Options{App: e.App, Scan: func(string) (string, error) { b.Fatal("scan"); return "", nil }}).(*model)
	m.Init()
	m.update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.settingsTextPanel()
	b.Run("Key", func(b *testing.B) {
		for b.Loop() {
			m.panel.off = 0
			_, c := m.update(tea.KeyMsg{Type: tea.KeyDown})
			drain(m, c)
			_ = m.View()
		}
	})
	b.Run("Fresh", func(b *testing.B) {
		for b.Loop() {
			_ = m.panelTextFresh()
		}
	})
}

// TestPanelTextFollowsItsInputs: the kept lines are redrawn when the text or the width changes.
func TestPanelTextFollowsItsInputs(t *testing.T) {
	e, _ := fixture(t)
	m := direct(t, e, 80, 24)
	m.panel = &panel{title: "t", lines: []string{"one two three four five six seven eight nine ten eleven twelve"}, wrap: true}
	first := m.panelText()
	if len(first) != 1 {
		t.Fatalf("80 wide: %q", first)
	}
	m.update(tea.WindowSizeMsg{Width: 30, Height: 24})
	if got := m.panelText(); len(got) < 2 {
		t.Errorf("30 wide: still %q", got)
	}
	m.panel.lines[0] = "changed"
	if got := m.panelText(); len(got) != 1 || got[0] != "changed" {
		t.Errorf("after the text changed: %q", got)
	}
	m.panel.lines = append(m.panel.lines, "more")
	if got := m.panelText(); len(got) != 2 {
		t.Errorf("after a line was added: %q", got)
	}
}

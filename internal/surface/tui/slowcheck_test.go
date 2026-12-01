package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
)

// The slow-check panel shows the whole text that would be sent, character by character with
// its indentation, however narrow the terminal (16 §2.14 "Slow checks").
func TestSlowCheckPanelIsExact(t *testing.T) {
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", "http://127.0.0.1:1/report") // nothing is sent
	for _, w := range []int{40, 80, 160} {
		e, _ := fixture(t)
		e.App.Ops.SetOrigin(oplog.TUI)
		e.App.Ops.Now = time.Now
		p := app.CheckPhases{Game: "1.6", Active: 3, Total: 4}
		for _, n := range strings.Fields("read defs patches harmony cache security save refs") {
			p.Add(n, 4000)
		}
		e.App.Ops.Begin(oplog.Row{Op: oplog.Check}).End(oplog.OK, p.Detail())
		m := direct(t, e, w, 24)
		m.panel = nil
		m.analyzeClock = &app.CheckClock{Began: time.Now().Add(-time.Minute)}
		m.offerSlowCheck()
		if m.panel == nil {
			t.Fatal("no prompt")
		}
		lines := m.panel.lines[m.panel.exact:m.panel.exactEnd]
		body := strings.Join(lines, "\n")
		if lines[0] != "{" || lines[len(lines)-1] != "}" || !strings.Contains(body, "\n  \"phases\": {") {
			t.Fatalf("the exact lines are not the body:\n%s", body)
		}
		for off := -1; m.panel.off != off; key(m, tea.KeyMsg{Type: tea.KeyDown}) {
			off = m.panel.off
			if v := m.View(); strings.Contains(v, "…") && off > 4 {
				t.Fatalf("width %d: a line is cut:\n%s", w, v)
			}
		}
		text := strings.Join(m.panelText(), "")
		if !strings.Contains(text, strings.ReplaceAll(body, "\n", "")) {
			t.Errorf("width %d: the panel does not show the whole body:\n%s", w, strings.Join(m.panelText(), "\n"))
		}
	}
}

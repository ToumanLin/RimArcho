package tui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/feedback"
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

// The panel for a player whose "Always send" was for other fields: esc sends nothing, enter
// sends once, a also stores the current version (16 §2.14 "Slow checks").
func TestSlowCheckPanelAnswers(t *testing.T) {
	for _, c := range []struct {
		key    tea.KeyMsg
		sent   int32
		stored string
	}{
		{tea.KeyMsg{Type: tea.KeyEsc}, 0, "always"},
		{tea.KeyMsg{Type: tea.KeyEnter}, 1, "always"},
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")}, 1, fmt.Sprintf("always:%d", feedback.TimingsSet)},
	} {
		var sent atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			sent.Add(1)
			w.Write([]byte(`{"ok":true}`))
		}))
		t.Setenv("RIMARCHO_FEEDBACK_RELAY", srv.URL+"/report")
		e, _ := fixture(t)
		e.App.Ops.SetOrigin(oplog.TUI)
		e.App.Ops.Now = time.Now
		if err := e.App.Store.SetMeta("cfg:feedback.timings", "always"); err != nil {
			t.Fatal(err)
		}
		p := app.CheckPhases{Game: "1.6", Active: 3, Total: 4}
		p.Add("defs", 40000)
		e.App.Ops.Begin(oplog.Row{Op: oplog.Check}).End(oplog.OK, p.Detail())
		m := direct(t, e, 80, 24)
		m.panel = nil
		m.analyzeClock = &app.CheckClock{Began: time.Now().Add(-time.Minute)}
		m.offerSlowCheck()
		if m.panel == nil {
			t.Fatalf("%s: no prompt", c.key)
		}
		key(m, c.key)
		srv.Close() // waits for what is on its way
		if m.panel != nil || sent.Load() != c.sent {
			t.Errorf("%s: %d sent, panel open %v", c.key, sent.Load(), m.panel != nil)
		}
		want := "ask"
		if c.stored != "always" {
			want = "always"
		}
		if got := e.App.Store.Meta("cfg:feedback.timings"); got != c.stored || cmds.Setting(e.App, "feedback.timings") != want {
			t.Errorf("%s: stored %q, applies as %q", c.key, got, cmds.Setting(e.App, "feedback.timings"))
		}
	}
}

// The settings panel shows what an always from an earlier version counts as, and the whole
// note of what is sent, as "always" can be chosen there without a prompt (16 §2.14).
func TestSettingsPanelShowsTimingsNote(t *testing.T) {
	t.Parallel()
	for _, w := range []int{40, 80, 160} {
		// Each width scrolls the panel a line at a time, a few seconds each: side by side.
		t.Run(fmt.Sprint(w), func(t *testing.T) {
			t.Parallel()
			settingsPanelShowsTimingsNote(t, w)
		})
	}
}

func settingsPanelShowsTimingsNote(t *testing.T, w int) {
	e, _ := fixture(t)
	if err := e.App.Store.SetMeta("cfg:feedback.timings", "always"); err != nil {
		t.Fatal(err)
	}
	m := direct(t, e, w, 24)
	m.settingsTextPanel()
	var shown strings.Builder
	for off := -1; m.panel.off != off; key(m, tea.KeyMsg{Type: tea.KeyDown}) {
		off = m.panel.off
		shown.WriteString(m.View())
	}
	text := strings.Join(strings.Fields(strings.Join(m.panelText(), " ")), " ")
	for _, s := range []string{"Send the timings of slow checks: Ask", "to a public GitHub issue", "no local paths or accounts"} {
		if !strings.Contains(text, s) {
			t.Errorf("width %d: no %q in the panel", w, s)
		}
	}
	if i := strings.Index(shown.String(), "After a check over 30"); i < 0 || !strings.Contains(shown.String(), "accounts") {
		t.Errorf("width %d: the note is cut", w)
	}
}

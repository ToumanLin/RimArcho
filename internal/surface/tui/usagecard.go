package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// offerUsageCard opens the daily usage count's one-time question (16 §2.14 "Usage count")
// as a panel: the question, what would be sent and its exact record, enter counts it, n is
// no thanks, esc decides later in Settings. It never replaces a panel the player has open:
// it waits for the panel to close.
func (m *model) offerUsageCard(c *view.UsageCard) tea.Cmd {
	if m.panel != nil {
		return tea.Tick(20*time.Second, func(time.Time) tea.Msg {
			return bgMsg{apply: func(m *model) tea.Cmd { return m.offerUsageCard(c) }}
		})
	}
	m.openPanel(c.Ask, c.Text+"\n\n"+c.Preview+"\n\n"+T("enter: count it; n: no thanks; esc: decide later in Settings"))
	m.panel.wrap = true // the sentences and the keys; the record stays exact
	m.panel.exact = strings.Count(c.Text, "\n") + 2
	m.panel.exactEnd = m.panel.exact + strings.Count(c.Preview, "\n") + 1
	a := m.app
	answer := func(on bool) func(*model) tea.Cmd {
		return func(m *model) tea.Cmd {
			m.panel = nil
			if err := view.SetUsagePing(a, on); err != nil {
				m.say(sayFail, err.Error())
			}
			return nil
		}
	}
	m.panel.onEnter = answer(true)
	m.panel.keys = map[string]func(*model) tea.Cmd{"n": answer(false)}
	return nil
}

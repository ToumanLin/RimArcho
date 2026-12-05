package tui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// Report a suspicious Mod (16 §4.5): the panel shows the whole of what is sent; enter asks
// for an optional note and sends it off the key path; the answer is a panel that says it is
// reviewed by hand, where enter opens the Workshop page for Steam's own report.

// suspectSentMsg is the relay's answer to a report.
type suspectSentMsg struct {
	p   *view.SuspectPreview
	err error
}

func (m *model) reportSuspect(ref string) tea.Cmd {
	p, err := view.BuildSuspect(m.app, ref, "")
	if err != nil {
		m.say(sayFail, m.humanize(err.Error()))
		return nil
	}
	m.openPanel(T("report suspicious mod"), p.Name+"\n\n"+m.panelWrap(p.Intro)+"\n\n"+T("what is sent")+"\n"+p.Body+"\n\nenter  "+T("send for review")+"   esc  "+T("cancel"))
	m.panel.onEnter = func(m *model) tea.Cmd {
		m.prompt = &prompt{label: T("note for the author (optional)") + ": ", submit: func(m *model, note string) tea.Cmd {
			m.say(sayBusy, T("sending…"))
			snap := m.snapshot() // a session of its own: keys go on using m.app
			return func() tea.Msg {
				a, err := snap.ReadSession()
				if err != nil {
					return suspectSentMsg{nil, err}
				}
				defer a.Close()
				r, err := view.SendSuspect(context.Background(), a, ref, note)
				return suspectSentMsg{r, err}
			}
		}}
		return nil
	}
	return nil
}

// suspectSent shows the answer.
func (m *model) suspectSent(msg suspectSentMsg) {
	if msg.err != nil {
		m.say(sayFail, msg.err.Error())
		return
	}
	m.say(sayOK, msg.p.Done)
	m.openPanel(T("report suspicious mod"), msg.p.Done+"\n\n"+m.panelWrap(msg.p.After)+"\n\nenter  "+T("report it on Steam too")+"\n"+msg.p.Steam)
	url := msg.p.Steam
	m.panel.onEnter = func(m *model) tea.Cmd { return m.open(url) }
}

// panelWrap breaks a sentence to the panel's width: panelLines cuts a longer line.
func (m *model) panelWrap(s string) string {
	return strings.Join(wrap(s, max(m.w-4, 10)), "\n")
}

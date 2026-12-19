package tui

import (
	"strings"

	"github.com/ToumanLin/RimArcho/internal/view"
	tea "github.com/charmbracelet/bubbletea"
)

func (m *model) verifySteamCopy(ws string) tea.Cmd {
	if !view.IsNumber(ws) {
		m.say(sayFail, T("Not a Workshop mod"))
		return nil
	}
	m.openCmdLine()
	m.cmdl.text = []rune("workshop verify " + ws)
	m.cmdl.cur = len(m.cmdl.text)
	return m.cmdSubmit()
}

// Keep the selection bound to this Workshop ID across prompts. Use the
// command runner's session and refresh path, not a second download worker.
func (m *model) workshopTools(ws string, local bool) tea.Cmd {
	if !view.IsNumber(ws) || strings.HasPrefix(ws, "0") {
		m.say(sayFail, T("Not a Workshop mod"))
		return nil
	}
	run := func(m *model, line string) tea.Cmd {
		m.openCmdLine()
		m.cmdl.text = []rune(line)
		m.cmdl.cur = len(m.cmdl.text)
		return m.cmdSubmit()
	}
	p := &panel{title: T("Workshop tools") + " · " + ws, choices: []string{T("Version history"), T("Download snapshot…")}}
	if local {
		p.choices = append(p.choices, T("Verify files"), T("Repair and verify…"), T("Check Steam copy"), T("Switch to Steam…"))
	}
	p.onPickAt = func(m *model, i int) tea.Cmd {
		switch i {
		case 0:
			return run(m, "workshop history "+ws)
		case 1:
			m.prompt = &prompt{label: T("Manifest ID") + ": ", submit: func(m *model, v string) tea.Cmd {
				v = strings.TrimSpace(v)
				if !view.IsNumber(v) || strings.HasPrefix(v, "0") {
					m.say(sayFail, T("Enter a numeric manifest ID."))
					return nil
				}
				return run(m, "workshop snapshot "+ws+" "+v)
			}}
		case 2:
			if local {
				return run(m, "subscribe workshop "+ws+" --verify")
			}
		case 3:
			if local {
				m.panel = &panel{title: T("Repair and verify") + " · " + ws, lines: []string{T("Repair replaces local edits with the latest Workshop version.")}, onEnter: func(m *model) tea.Cmd { return run(m, "subscribe workshop "+ws+" --repair") }}
			}
		case 4:
			if local {
				return run(m, "workshop handoff "+ws)
			}
		case 5:
			if local {
				m.panel = &panel{title: T("Switch to Steam") + " · " + ws, lines: []string{
					T("Requires a Steam-installed copy. Steam may subscribe and download updates."),
					T("Lists switch to Steam. The local copy, including edits, may go to the recycle bin.")}, onEnter: func(m *model) tea.Cmd { return run(m, "workshop handoff "+ws+" --apply") }}
			}
		}
		return nil
	}
	m.panel = p
	return nil
}

func (m *model) offerSteamRepair(ws string) {
	if !view.IsNumber(ws) {
		return
	}
	m.panel.title += "   r  " + T("Repair and verify…")
	m.panel.keys = map[string]func(*model) tea.Cmd{"r": func(m *model) tea.Cmd {
		m.panel = &panel{title: T("Repair and verify") + " · " + ws, lines: []string{T("Repair replaces local edits with the latest Workshop version.")}, onEnter: func(m *model) tea.Cmd {
			m.openCmdLine()
			m.cmdl.text = []rune("workshop verify " + ws + " --repair")
			m.cmdl.cur = len(m.cmdl.text)
			return m.cmdSubmit()
		}}
		return nil
	}}
}

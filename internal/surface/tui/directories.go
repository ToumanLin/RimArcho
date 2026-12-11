package tui

import (
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
	tea "github.com/charmbracelet/bubbletea"
)

func (m *model) promptDirectories() bool {
	dirs, err := m.app.ManagedDirectories()
	if err != nil {
		m.say(sayFail, err.Error())
		return false
	}
	p := &panel{title: T("some directories need their new location")}
	ids := map[string]app.ManagedDirectory{}
	for _, d := range view.DirectoriesToLocate(dirs) {
		if !view.DirectoryNeedsLocation(d) {
			continue
		}
		label := view.DirectoryLabel(d) + "  " + d.Path
		p.choices = append(p.choices, label)
		ids[label] = d
	}
	if len(p.choices) == 0 {
		return false
	}
	p.choices = append(p.choices, T("skip for now"))
	p.onPick = func(m *model, choice string) tea.Cmd {
		if d, ok := ids[choice]; ok {
			return m.locateDirectory(d.ID, choice, d.Configs)
		}
		return nil
	}
	m.panel = p
	return true
}

// locateDirectory asks for a folder's new place. configs: a game folder's Game Configs when
// several share it; the prompt names them, as they all move with it (03 §6).
func (m *model) locateDirectory(id, label string, configs []string) tea.Cmd {
	ask := label + "  "
	if len(configs) > 1 {
		ask += T("every Game Config on this game folder moves with it:") + " " + strings.Join(configs, ", ") + "  "
	}
	m.prompt = &prompt{label: ask + T("new directory path") + ": ", submit: func(m *model, text string) tea.Cmd {
		if strings.TrimSpace(text) == "" {
			return nil
		}
		if err := m.app.SetDirectory(id, text); err != nil {
			m.say(sayFail, err.Error())
			return m.locateDirectory(id, label, configs)
		}
		m.reload()
		m.say(sayOK, T("done"))
		m.promptDirectories()
		return nil
	}}
	return nil
}

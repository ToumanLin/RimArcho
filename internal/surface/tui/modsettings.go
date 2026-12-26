package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Mod settings from the command palette (16 §2.9 "Mod settings"): the current list's Mods
// that have settings as a panel, with up to settingsShown values of each file. The panel
// only reads: values change on the GUI page, with archo mod-settings set, or in the game.

const settingsShown = 10

func (m *model) modSettingsPanel() tea.Cmd {
	l, err := m.app.ModSettings()
	if err != nil {
		m.say(sayFail, err.Error())
		return nil
	}
	m.openPanel(T("Mod options"), modSettingsText(l))
	m.panel.nav, m.panel.navSub = 8, view.PageModSettings
	return nil
}

// modOptionsOf is the panel of one Mod's settings, from its row (GitHub #112).
func (m *model) modOptionsOf(id string) tea.Cmd {
	ix, err := m.app.Index()
	if err != nil || ix.ByID[id] == nil {
		return nil
	}
	mod := ix.ByID[id]
	sm, err := m.app.ModSettingsOf(mod)
	if err != nil {
		m.say(sayFail, err.Error())
		return nil
	}
	l := &app.ModSettingsList{Config: filepath.Join(ix.Env.UserDataRoot, "Config"), Mods: []app.ModSettingsMod{*sm}}
	m.openPanel(T("Mod options")+"  "+mod.DisplayName(), modSettingsText(l))
	return nil
}

// windowLine is one thing the game's window drew, in its words: a heading, a button in
// brackets, the open tab between rules (the others are left out), else label and value.
func windowLine(c view.WindowRow) string {
	switch c.Kind {
	case "label":
		return "    " + c.Label + "\n"
	case "button":
		return "    [" + c.Label + "]\n"
	case "tab":
		if c.Value != "True" {
			return ""
		}
		return "    ── " + c.Label + " ──\n"
	}
	label := view.WindowLabel(c.Label)
	if c.Note != "" {
		label += " " + c.Note
	}
	return "    " + label + ": " + c.Text + "\n"
}

// modSettingsText is the page as panel text.
func modSettingsText(l *app.ModSettingsList) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", T("Folder"), l.Config)
	b.WriteString(T("Simple values change on the GUI's Mod options page, with archo mod-settings set, or in the game") + "\n")
	if len(l.Mods) == 0 {
		b.WriteString("\n" + T("No mod in this list has a settings file, and Archo Monitor has not recorded a settings window yet.") + "\n")
		return b.String()
	}
	for i := range l.Mods {
		sm := &l.Mods[i]
		for _, f := range sm.Files {
			d := view.ModSettingsFileDetail(sm, f.Key())
			head := sm.Name
			switch {
			case f.Kind == app.SettingsKindHugsLib && f.Title != "":
				head += "  HugsLib “" + f.Title + "”"
			case f.Kind == app.SettingsKindHugsLib:
				head += "  HugsLib"
			case f.Title != "":
				head += "  “" + f.Title + "”"
			}
			fmt.Fprintf(&b, "\n%s  %s\n", head, f.File)
			if w := d.Window; w != nil {
				fmt.Fprintf(&b, "  %s\n", Tf("In the game's window (%s)", w.Seen))
				if w.Older {
					fmt.Fprintf(&b, "  %s\n", T("Changed since then: the file's stored values are current"))
				}
				for j, c := range w.Controls {
					if j == settingsShown {
						fmt.Fprintf(&b, "    … %d\n", len(w.Controls)-settingsShown)
						break
					}
					b.WriteString(windowLine(c))
				}
			}
			switch {
			case d.Error != "":
				fmt.Fprintf(&b, "  %s\n", d.Error)
			case !d.Exists && d.Kind == "":
				fmt.Fprintf(&b, "  %s\n", T("Defaults (no file yet)"))
			case len(d.Values) == 0:
				fmt.Fprintf(&b, "  %s\n", T("The file stores no values: all are defaults"))
			}
			for j, v := range d.Values {
				if j == settingsShown {
					fmt.Fprintf(&b, "  … %d\n", len(d.Values)-settingsShown)
					break
				}
				switch {
				case v.Default != "":
					fmt.Fprintf(&b, "  %s: %s  (%s)\n", v.Key, v.Text, Tf("Default %s", v.Default))
				case v.AtDefault:
					fmt.Fprintf(&b, "  %s: %s  (%s)\n", v.Key, v.Text, T("default"))
				default:
					fmt.Fprintf(&b, "  %s: %s\n", v.Key, v.Text)
				}
			}
		}
	}
	b.WriteString("\n" + T("A value missing from the file is at its default") + "\n: archo mod-settings <ref>\n")
	return b.String()
}

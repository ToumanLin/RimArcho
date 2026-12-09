package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Texture optimisation from the command palette (10 §2, 16 §2.14): the current plan's textures as a
// panel, with the commands that convert and take them back (run them on the : line). One
// copy at a time is Mod library's optimise textures (the shared op table).

// texturesText is the page as panel text.
func texturesText(p *view.TexturePage) string {
	var b strings.Builder
	if p.Game17 {
		return textures17Text(p)
	}
	fmt.Fprintf(&b, "%s: %s\n", T("encoder"), p.Tool)
	if !p.ToolOK && p.Offer != "" {
		fmt.Fprintf(&b, "  %s → %s\n  : archo textures tool --install\n", p.Offer, p.OfferTo)
	}
	b.WriteString(T("the PNGs stay; RimArcho writes a .dds next to each and can take them all back") + "\n\n")
	fmt.Fprintf(&b, "%s  %s\n", T("what is there"), Tf("%d mods", p.Mods))
	fmt.Fprintf(&b, "  %s\n", p.PNG)
	if p.Ours != "" {
		fmt.Fprintf(&b, "  %s: %s\n", T("RimArcho's DDS"), p.Ours)
	}
	if p.StaleText != "" {
		fmt.Fprintf(&b, "  ⚠ %s\n", p.StaleText)
	}
	fmt.Fprintf(&b, "\n%s  %s\n", T("what converting does"), view.TextureScaleLabel(p.Scale))
	for _, f := range p.EstFacts {
		fmt.Fprintf(&b, "  %s\n", f)
	}
	if p.UpToDate > 0 {
		fmt.Fprintf(&b, "  %s\n", Tf("%d up to date", p.UpToDate))
	}
	if p.LeftAlone > 0 {
		fmt.Fprintf(&b, "  %s\n", Tf("%d left alone (a DDS of the mod's own, or another format of the same name)", p.LeftAlone))
	}
	b.WriteString("\n")
	for i, r := range p.Rows {
		if i == 20 {
			fmt.Fprintf(&b, "  … %d\n", len(p.Rows)-20)
			break
		}
		l := fmt.Sprintf("  %s  PNG %s", r.Name, r.PNG)
		if r.Convert > 0 {
			l += "  " + T("to convert") + " " + fmt.Sprint(r.Convert)
		}
		if r.DDS != "" {
			l += "  DDS " + r.DDS
		}
		if r.Stale > 0 {
			l += "  ⚠ " + T("stale") + " " + fmt.Sprint(r.Stale)
		}
		b.WriteString(l + "\n")
	}
	b.WriteString("\n: archo textures optimize --plan --dry-run\n: archo textures optimize --plan\n: archo textures optimize --plan --scale 50\n: archo textures clean --plan\n")
	return b.String()
}

// textures17Text is the panel on RimWorld 1.7 (10 §2): the game encodes PNG textures itself,
// so nothing is converted; RimArcho's earlier DDS can go back, and the caches are listed.
func textures17Text(p *view.TexturePage) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n  %s\n  %s\n", T("the game encodes PNG textures itself"),
		T("it picks each texture's format and keeps the result in its texture cache, so only the first launch takes longer"),
		T("a DDS next to a PNG skips that choice: RimArcho converts nothing for 1.7"))
	if p.Made != "" {
		fmt.Fprintf(&b, "\n%s: %s\n  %s\n: archo textures clean --all\n", T("RimArcho's DDS"), p.Made, T("made earlier: remove them and the game encodes those textures itself"))
	}
	b.WriteString("\n" + T("the game's texture cache") + "\n: archo textures cache\n: archo textures cache clean --dry-run\n")
	return b.String()
}

func (m *model) texturesPanel() tea.Cmd {
	key := m.pageKey()
	if m.texturePanel != nil && m.textureKey == key {
		m.texturePanel.off = 0
		m.panel = m.texturePanel
		return nil
	}
	m.openPanel(T("texture optimisation"), T("loading…"))
	panel := m.panel
	panel.wrap, panel.nav = true, 7
	if m.texturePanel != nil {
		panel.lines = m.texturePanel.lines
	}
	valid := func(m *model) bool { return m.panel == panel && m.pageKey() == key }
	return m.bgWhen(valid, func(a *app.App) func(*model) tea.Cmd {
		p, err := view.TexturePageOf(a, app.TexPlan, 100)
		return func(m *model) tea.Cmd {
			if err != nil {
				m.say(sayFail, m.humanize(err.Error()))
				return nil
			}
			panel.lines = strings.Split(strings.TrimRight(texturesText(p), "\n"), "\n")
			m.texturePanel, m.textureKey = panel, key
			return nil
		}
	})
}

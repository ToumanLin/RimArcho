package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// The open list's groups in the terminal (07 §2.6): Enabled shows each group's heading above
// its Mods and says which group a Mod outside belongs to. Moving Mods with J K or m puts them
// in and out of groups as in the window; naming, locking and removing groups are commands
// (archo group …).

// markGroups gives Enabled's rows the group they show in.
func (m *model) markGroups() {
	if len(m.st.Groups) == 0 {
		return
	}
	pl, items := m.st.Place(), m.cols[cActive].items
	for i := range items {
		if i >= len(pl.In) {
			return
		}
		it := &items[i]
		if it.group = pl.In[i]; it.group != 0 {
			it.depth = 1
			if m.st.Groups.ByID(it.group).In != 0 {
				it.depth = 2
			}
		}
		if pl.Outside(i) {
			it.outside = m.st.Groups.ByID(pl.Of[i]).Name
		}
	}
}

// groupHeads are the heading lines above row vi: the groups it is in and the row above is not.
func (m *model) groupHeads(c *column, vi, w int) []string {
	if c.kind != cActive || m.st == nil || len(m.st.Groups) == 0 {
		return nil
	}
	path := func(g int) []int {
		if g == 0 {
			return nil
		}
		if up := m.st.Groups.ByID(g).In; up != 0 {
			return []int{up, g}
		}
		return []int{g}
	}
	is, was := path(c.items[c.view[vi]].group), []int(nil)
	if vi > 0 {
		was = path(c.items[c.view[vi-1]].group)
	}
	var out []string
	for d, g := range is {
		if d < len(was) && was[d] == g {
			continue
		}
		x := m.st.Groups.ByID(g)
		line := "  " + strings.Repeat("│ ", d) + x.Name
		if x.Lock {
			line += " · " + T("Order locked")
		}
		out = append(out, sText.Bold(true).Render(fit(line, w)))
	}
	return out
}

// groupTopics shows what Group by topic would do and does it on a yes (07 §2.7).
func (m *model) groupTopics() tea.Cmd {
	v, err := view.TopicGroups(m.app)
	if err != nil {
		m.say(sayFail, m.humanize(err.Error()))
		return nil
	}
	if v.Adds == 0 {
		m.say(sayInfo, T("No ungrouped Mods share a tag: a group needs 3 or more."))
		return nil
	}
	top := 0
	for _, g := range v.Groups {
		if !g.Sub {
			top++
		}
	}
	sum := Tf("%d Mods into %d groups", v.Adds, top)
	if n := len(v.Groups) - top; n > 0 {
		sum += " · " + Tf("with %d sub-groups", n)
	}
	lines := []string{sum + " · " + Tf("%d change place (the list is sorted)", v.Moved)}
	add := func(head string, ms []view.TopicModView, pad string) {
		lines = append(lines, "", pad+head)
		for _, x := range ms {
			lines = append(lines, strings.TrimRight(pad+"  "+strings.Join([]string{x.Name, x.Why, x.Outside}, "  "), " "))
		}
	}
	for _, g := range v.Groups {
		pad := ""
		if g.Sub {
			pad = "  "
		}
		head := g.Name + " " + itoa(g.Total)
		if !g.Own && !g.Sub {
			head += "  " + T("Suggested tag")
		}
		add(head, g.Mods, pad)
	}
	if len(v.Few) > 0 {
		add(T("Too few with the same tag")+" "+itoa(len(v.Few)), v.Few, "")
	}
	if len(v.Loose) > 0 {
		add(T("Kept out of a group by the load order")+" "+itoa(len(v.Loose)), v.Loose, "")
	}
	if len(v.None) > 0 {
		add(T("No tag and no clear topic")+" "+itoa(len(v.None)), v.None, "")
	}
	no, yes := T("Cancel"), Tf("Group %d Mods", v.Adds)
	m.panel = &panel{title: T("Group by topic"), lines: lines, choices: []string{no, yes}, onPick: func(m *model, value string) tea.Cmd {
		if value == yes {
			m.verb(view.ApplyTopicGroups(m.app, v.Plan))
		}
		return nil
	}}
	return nil
}

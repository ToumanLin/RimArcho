package tui

import (
	"fmt"
	"slices"
	"strings"

	"strconv"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// The command palette (16 §3.5): ctrl+k, a "❯" input line over a result list in the style of
// magpie's picker. It finds commands (by their Chinese name or English alias), mods (enter
// jumps to the mod) and the other environments. Ranking: prefix > substring > subsequence
// > description; ties go to commands, then the shorter name.

type palKind int

const (
	palCommand palKind = view.PalCommand
	palEnv     palKind = view.PalEnv
	palMod     palKind = view.PalMod
	palPlan    palKind = view.PalPlan
)

type palItem struct {
	kind  palKind
	id    string // a command's ID (view.Commands)
	name  string // shown
	alias string // English alias of a command
	match string // matches but is not shown: a command's ID
	desc  string // matched last: package id and author of a mod, what a command does
	run   func(m *model) tea.Cmd
	score int
}

type palette struct {
	query   string
	sel     int
	results []palItem
}

// palRun: what each shared command (view.Commands) does here, with the key that also does it.
// palNav: the navigation entry and sub-entry of a palette command that opens a panel.
var palNav = map[string]struct {
	nav int
	sub string
}{
	"log": {3, ""}, "packs": {5, ""}, "textures": {7, ""}, "env": {8, ""},
	"plans": {4, view.PagePlans}, "mod-settings": {8, view.PageModSettings},
}

func (m *model) palRun(id string) func(m *model) tea.Cmd {
	run := m.palRunOf(id)
	nav, ok := palNav[id]
	if !ok {
		return run
	}
	return func(m *model) tea.Cmd {
		cmd := run(m)
		if m.panel != nil && m.panel.nav == 0 {
			m.panel.nav, m.panel.navSub = nav.nav, nav.sub
		}
		return cmd
	}
}

func (m *model) palRunOf(id string) func(m *model) tea.Cmd {
	list := func(key string) func(m *model) tea.Cmd {
		return func(m *model) tea.Cmd { m.tab = tabList; return m.listKey(key) }
	}
	switch id {
	case "sort":
		return list("S")
	case "save":
		return list("w")
	case "launch":
		return list("L")
	case "preview-sort", "preview-save", "preview-launch":
		what := strings.TrimPrefix(id, "preview-")
		return func(m *model) tea.Cmd { m.tab = tabList; return m.listPreview(what) }
	case "group-topics":
		return func(m *model) tea.Cmd { m.tab = tabList; return m.groupTopics() }
	case "undo":
		return list("u")
	case "redo":
		return list("ctrl+r")
	case "needs":
		return func(m *model) tea.Cmd { m.tab = tabProblems; return m.ensureProblems() }
	case "changes":
		return func(m *model) tea.Cmd { m.tab = tabChanges; m.loadChanges(); return nil }
	case "library":
		return func(m *model) tea.Cmd { return m.openLibrary() }
	case "subscribe":
		return func(m *model) tea.Cmd { return m.openAdd("") }
	case "search-files":
		return func(m *model) tea.Cmd { return m.openSearch() }
	case "mod-settings":
		return func(m *model) tea.Cmd { return m.modSettingsPanel() }
	case "rules":
		return func(m *model) tea.Cmd { return m.openRules(nil) }
	case "rescan":
		return func(m *model) tea.Cmd { return m.startScan() }
	case "analyze":
		return func(m *model) tea.Cmd { return m.startAnalyze() }
	case "log":
		return func(m *model) tea.Cmd { return m.chooseLog() }
	case "env":
		return func(m *model) tea.Cmd { return m.chooseEnv() }
	case "plans":
		return func(m *model) tea.Cmd { return m.choosePlan() }
	case "new-plan":
		return func(m *model) tea.Cmd { return m.newPlan() }
	}
	return m.palRunMore(id)
}

// palRunMore is palRunOf for the palette entries from "restore-all" on.
func (m *model) palRunMore(id string) func(m *model) tea.Cmd {
	list := func(key string) func(m *model) tea.Cmd {
		return func(m *model) tea.Cmd { m.tab = tabList; return m.listKey(key) }
	}
	switch id {
	case "restore-all":
		return list("T")
	case "stage-all":
		return func(m *model) tea.Cmd {
			if m.verb(view.StageAll(m.app)) {
				m.clearSel()
			}
			return m.requestDetail()
		}
	case "import":
		return func(m *model) tea.Cmd { return m.importPrompt() }
	case "export":
		return func(m *model) tea.Cmd { m.tab = tabList; return m.exportChoice() }
	case "filter":
		return list("/")
	case "search-split":
		// searching one list only is the window's (16 §2.5, GitHub #81); here the search covers both
		return func(m *model) tea.Cmd { m.status = T("Searching one list only works in the window"); return nil }
	case "details":
		return list("enter")
	case "tech":
		return list("i")
	case "tags":
		return list("g")
	case "cli":
		return func(m *model) tea.Cmd {
			m.tab = tabList
			return m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(":")})
		}
	case "tasks":
		return func(m *model) tea.Cmd { m.showTasks(); return nil }
	case "packs":
		// The packs as text (10); build and play them with the commands shown.
		return func(m *model) tea.Cmd { return m.packsPanel() }
	case "settings":
		// The settings page as text (16 §2.14); each value says the command that changes it.
		return func(m *model) tea.Cmd { return m.settingsTextPanel() }
	case "feedback":
		return func(m *model) tea.Cmd { m.fbSeed = nil; return m.feedbackPanel(view.FeedbackProblem{}) }
	case "uninstall":
		return func(m *model) tea.Cmd { return m.uninstallPanel() }
	case "update":
		return func(m *model) tea.Cmd { return m.selfUpdatePanel() }
	case "textures":
		return func(m *model) tea.Cmd { return m.texturesPanel() }
	case "help":
		return func(m *model) tea.Cmd { return m.helpPage() }
	case "quit":
		return func(m *model) tea.Cmd { m.quitting = true; return tea.Quit }
	}
	return func(m *model) tea.Cmd { return nil }
}

// packsPanel shows the packs as text (10); build and play them with the commands shown.
func (m *model) packsPanel() tea.Cmd {
	var b strings.Builder
	rows, others, err := view.PackRows(m.app)
	if err != nil {
		b.WriteString(view.ErrorText(err.Error()) + "\n")
	}
	if others > 0 {
		b.WriteString(Tf("%d packs belong to other games (archo pack list)", others) + "\n\n")
	}
	// Builds running (the window's, the CLI's) or cut short.
	if un, err := view.UnfinishedRows(m.app); err == nil {
		for _, u := range un {
			if u.Running {
				fmt.Fprintf(&b, "%s\n  %s\n  : archo pack stop %q\n\n", Tf("Creating pack %s", u.Name), u.Facts, u.Name)
			} else {
				fmt.Fprintf(&b, "⚠ %s\n  %s\n  : archo pack build %q\n  : archo pack remove %q --unfinished\n\n", u.Name, u.Facts, u.Name, u.Name)
			}
		}
	}
	for _, r := range rows {
		fmt.Fprintf(&b, "%s\n  %s, %s\n  : archo pack launch %q\n\n", r.Name, r.Facts, r.Played, r.Name)
	}
	if len(rows) == 0 {
		b.WriteString(T("No packs yet. A pack fixes the current list (every mod as it is now, without the files of other game versions) and plays with its own saves.") + "\n\n")
	}
	b.WriteString(": archo pack build <name>\n")
	m.openPanel(T("Packs"), b.String())
	m.panel.wrap = true // prose: it wraps (16 §9.1)
	return nil
}

// settingsTextPanel shows the settings page as text (16 §2.14); each value says the
// command that changes it. A group of sections names each section under it, one step in.
func (m *model) settingsTextPanel() tea.Cmd {
	var b strings.Builder
	groups := view.SettingsPage(m.app, m.st)
	groups = slices.Insert(groups, 1, view.EnvGroups(m.app, m.st)...)
	for _, g := range groups {
		b.WriteString(g.Title + "\n")
		if len(g.Sections) == 0 {
			settingsText(&b, g, "")
			b.WriteString("\n")
			continue
		}
		for _, s := range g.Sections {
			b.WriteString("  " + s.Title + "\n")
			settingsText(&b, s, "  ")
			b.WriteString("\n")
		}
	}
	m.openPanel(T("Settings"), b.String())
	m.panel.wrap = true // a note is read to its end before choosing (16 §2.14)
	return nil
}

// settingsText writes a group's note and rows, each line after in.
func settingsText(b *strings.Builder, g view.SettingGroup, in string) {
	if g.Note != "" {
		fmt.Fprintf(b, "%s  %s\n", in, g.Note)
	}
	// About's author: every line and link in full (16 §2.14)
	if c := g.Author; c != nil {
		fmt.Fprintf(b, "%s  %s  %s\n", in, c.Name, c.Handle)
		for _, l := range append(slices.Clone(c.Lines), c.Seeking) {
			fmt.Fprintf(b, "%s  %s\n", in, l)
		}
		for _, link := range c.Links {
			fmt.Fprintf(b, "%s    %s: %s\n", in, link.Label, link.URL)
		}
	}
	// the changelog is long: the running version's heading here, the text in the window
	if c := g.Changelog; c != nil && len(c.Versions) > 0 {
		for _, v := range c.Versions {
			if v.Current {
				fmt.Fprintf(b, "%s  %s  %s\n", in, v.Title, v.Note)
			}
		}
		fmt.Fprintf(b, "%s    %s\n", in, Tf("%d versions: read them in the window (archo gui) or in CHANGELOG.md", len(c.Versions)))
	}
	for _, it := range g.Items {
		value := it.Value
		if it.URL != "" {
			value = it.URL
		}
		for i, choice := range it.Choices {
			if choice == value && i < len(it.ChoiceLabels) {
				value = it.ChoiceLabels[i]
				break
			}
		}
		fmt.Fprintf(b, "%s  %s: %s", in, it.Label, value)
		if it.ValueNote != "" {
			fmt.Fprintf(b, "  %s", it.ValueNote)
		}
		b.WriteString("\n")
		for _, link := range it.Links {
			fmt.Fprintf(b, "%s    %s: %s\n", in, link.Label, link.URL)
		}
		if it.Note != "" {
			fmt.Fprintf(b, "%s    %s\n", in, it.Note)
		}
		if d := it.Details; d != nil && (it.Key == "network.fallback" || it.Key == "facts.share" || it.Key == "feedback.timings") { // Settings › accounts and network › privacy: what is sent, in full (16 §2.14)
			fmt.Fprintf(b, "%s    %s:\n", in, d.Summary)
			for _, line := range strings.Split(d.Text, "\n") {
				fmt.Fprintf(b, "%s      %s\n", in, line)
			}
		}
		if len(it.Argv) > 0 {
			command := strings.Join(it.Argv, " ")
			if it.Key == "network.fallback" {
				command = strings.Replace(command, "{}", "on|off", 1)
			}
			fmt.Fprintf(b, "%s    : archo %s\n", in, command)
		}
		if len(it.MoveArgv) > 0 {
			fmt.Fprintf(b, "%s    : archo %s\n", in, strings.Join(it.MoveArgv, " "))
		}
		for _, a := range it.Actions {
			if a.Argv[0] == "import-managers" || a.Argv[0] == "guide-preview" {
				fmt.Fprintf(b, "%s    %s  : archo gui\n", in, a.Label)
				continue
			}
			if a.Argv[0] == "game-page" { // the Game Config page; from the command line, env add
				fmt.Fprintf(b, "%s    %s  : archo env add <name> --game <folder>\n", in, a.Label)
				continue
			}
			if a.Argv[0] == "feedback" { // a panel, not a command (16 §2.14)
				fmt.Fprintf(b, "%s    %s  ctrl+k %s\n", in, a.Label, T("feedback"))
				continue
			}
			argv := strings.Join(a.Argv, " ")
			if a.Argv[len(a.Argv)-1] == "" {
				argv += strconv.Quote("")
			}
			fmt.Fprintf(b, "%s    %s  : archo %s\n", in, a.Label, argv)
		}
	}
}

// palCommands: every command of the main screen.
func (m *model) palCommands() []palItem {
	var out []palItem
	for _, e := range view.CommandEntries() {
		out = append(out, palItem{kind: palCommand, id: e.ID, name: e.Name, alias: e.Alias, match: e.Match, desc: e.Desc, run: m.palRun(e.ID)})
	}
	return out
}

// palAll: commands, then the other environments, then every mod.
func (m *model) palAll() []palItem {
	out := m.palCommands()
	if envs := view.EnvironmentRows(m.app, ""); len(envs) > 0 {
		for _, e := range envs {
			name := e.Name
			label := Tf("Switch to %s", name) + "  " + e.Installation
			if name == m.envName {
				label = name + "  " + e.Installation + "  " + T("Current")
			}
			out = append(out, palItem{kind: palEnv, name: label, alias: name, run: func(m *model) tea.Cmd {
				m.app.EnvName = ""
				if m.act(Tf("Switched to %s", name), "env", "use", name) {
					m.switched()
				}
				return m.requestDetail()
			}})
		}
	}
	// the other plans: enter switches to one (16 §9.1)
	if rows, err := view.PlanRows(m.app); err == nil {
		for _, e := range view.PlanEntries(rows) {
			id := view.PlanOfPage(e.ID)
			out = append(out, palItem{kind: palPlan, name: e.Name, alias: e.Alias, desc: e.Desc, run: func(m *model) tea.Cmd { return m.openPlan(id) }})
		}
	}
	seen := map[string]bool{}
	for k := range m.cols {
		for i := range m.cols[k].items {
			it := &m.cols[k].items[i]
			if it.id == "" || seen[it.id] {
				continue
			}
			seen[it.id] = true
			id := it.id
			out = append(out, palItem{kind: palMod, name: it.name, desc: it.pkg + " " + it.v.Author, run: func(m *model) tea.Cmd { return m.jumpTo(id) }})
		}
	}
	return out
}

// palScore ranks one candidate for q (view.PalScore).
func palScore(q string, it palItem) int {
	return view.PalScore(q, view.PalEntry{Name: it.name, Alias: it.alias, Match: it.match, Desc: it.desc})
}

func (m *model) palFilter() {
	p := m.pal
	all := m.palAll()
	// a command's entry carries its ID, so the screen's own commands come first (16 §3.5),
	// as in the window; the rest carry their index
	entries := make([]view.PalEntry, len(all))
	cmdAt := map[string]int{}
	for i, it := range all {
		id := strconv.Itoa(i)
		if it.kind == palCommand && it.id != "" {
			id, cmdAt[it.id] = it.id, i
		}
		entries[i] = view.PalEntry{Kind: int(it.kind), ID: id, Name: it.name, Alias: it.alias, Match: it.match, Desc: it.desc}
	}
	p.results = p.results[:0]
	for _, e := range view.PalRankPage(p.query, m.pageName(), entries) {
		n, ok := cmdAt[e.ID]
		if !ok || e.Kind != int(palCommand) {
			n, _ = strconv.Atoi(e.ID)
		}
		it := all[n]
		it.score = e.Score
		p.results = append(p.results, it)
	}
	p.sel = max(0, min(p.sel, len(p.results)-1))
}

func (m *model) openPalette() tea.Cmd {
	m.pal = &palette{}
	m.palFilter()
	return nil
}

func (m *model) paletteKey(k tea.KeyMsg) tea.Cmd {
	p := m.pal
	switch k.Type {
	case tea.KeyEsc, tea.KeyCtrlK:
		m.pal = nil
		return nil
	case tea.KeyEnter:
		m.pal = nil
		if p.sel < len(p.results) {
			cmd := p.results[p.sel].run(m)
			if m.tab != tabList {
				m.full = false // the full detail belongs to the lists; left set, it takes the new page's keys
			}
			return cmd
		}
		return nil
	case tea.KeyUp, tea.KeyLeft, tea.KeyCtrlP: // 16 §3.3: in a popup both pairs of arrows choose
		p.sel = max(p.sel-1, 0)
		return nil
	case tea.KeyDown, tea.KeyRight, tea.KeyCtrlN, tea.KeyTab:
		p.sel = min(p.sel+1, max(len(p.results)-1, 0))
		return nil
	case tea.KeyBackspace:
		if r := []rune(p.query); len(r) > 0 {
			p.query = string(r[:len(r)-1])
		}
	case tea.KeyCtrlU:
		p.query = ""
	case tea.KeySpace:
		p.query += " "
	case tea.KeyRunes:
		p.query += string(k.Runes)
	default:
		return nil
	}
	p.sel = 0
	m.palFilter()
	return nil
}

// paletteLines draws the palette over the body: the input line, then the results.
func (m *model) paletteLines(n int) []string {
	p := m.pal
	w := m.w
	// the input's cursor is the filter bar's ▌ (one cursor style, 16 §7)
	out := []string{"  " + sAccent.Render(markPrompt+" ") + sText.Render(p.query) + sDimS.Render(fit("▌", max(w-4-width.StringWidth(p.query), 1))), ""}
	// commands are what the palette is for and carry no tag; a Mod, game or list says so
	kinds := map[palKind]string{palMod: "Mod", palEnv: T("Game config"), palPlan: T("List")}
	rows := max(n-len(out), 1)
	off := max(0, p.sel-rows+1)
	for i := off; i < len(p.results) && len(out) < n; i++ {
		it := p.results[i]
		tag := kinds[it.kind]
		tw := width.StringWidth(tag)
		name := it.name

		if it.kind == palCommand && it.alias != "" && it.alias != it.name {
			name += "  " + sDimS.Render(it.alias)
		}
		left := w - 6 - tw - 2
		line := clip(name, left)
		if i == p.sel {
			out = append(out, "  "+sAccent.Render(markSel)+" "+sSel.Render(fit(stripANSIWidth(name), left))+"  "+sDimS.Render(tag))
			continue
		}
		out = append(out, "    "+line+"  "+sDimS.Render(tag))
	}
	if len(p.results) == 0 {
		out = append(out, "    "+sDimS.Render(fit(T("Nothing matches"), w-4)))
	}
	return out
}

// jumpTo selects a mod in the column that holds it, clearing that column's search when the
// search hides it.
func (m *model) jumpTo(id string) tea.Cmd {
	m.tab, m.full, m.insp = tabList, false, nil
	for k := range m.cols {
		c := &m.cols[k]
		idx := -1
		for i := range c.items {
			if c.items[i].id == id {
				idx = i
			}
		}
		if idx < 0 {
			continue
		}
		in := false
		for _, v := range c.view {
			if v == idx {
				in = true
			}
		}
		if !in {
			if colKind(k) == cStaging {
				c.filter = ""
			} else {
				m.bar.search, m.bar.filters = "", nil // the bar hides it: show every row
				m.barCache = nil
				m.refilterBar()
			}
			m.refilterCol(colKind(k), id)
		} else {
			m.refilterCol(colKind(k), id)
		}
		m.focus = colKind(k)
		c.scroll(m.rowsShown() - 1)
		m.detailRef = ""
		return m.requestDetail()
	}
	return nil
}

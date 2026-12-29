package tui

import (
	"errors"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Can it run (16 §5). The items, their wording and their actions are view.BuildNeeds (16 §1);
// here each action gets its key and the screen is drawn.

type needKey struct {
	key, label string
	run        func(m *model) tea.Cmd
}

// need is one item of the screen: the shared item and its keys.
type need struct {
	phaseHeading string
	group        int
	section      int            // the section it is shown in (view.SectionOf, 16 §2.4)
	evidence     *view.Evidence // where the claim comes from: the chip under the item
	text         string
	keys         []needKey
	counted      bool     // in the top bar's number; false for the folded stale log
	mods         []string // instance ids: the first carries the row icon
	status       int      // statusErr, statusWarn or statusLog for the row icon
	dim          bool
	parts        []string
	fold         bool
	also         []string // what merged into it (view.Need.Also): faint lines under the text
}

func (m *model) toNeeds(items []view.Need) []need {
	out := make([]need, 0, len(items))
	for _, it := range items {
		// shown inside another item, or handled on another page (16 §2.4)
		if it.Into != "" || it.Section == view.SectionElsewhere {
			continue
		}
		n := need{group: it.Group, section: it.Section, phaseHeading: it.PhaseHeading, evidence: it.Evidence, text: it.Text, counted: it.Counted, mods: it.Mods, status: it.Status, dim: it.Dim, parts: it.Parts, fold: it.Fold, also: it.Also}
		for _, a := range it.Actions {
			n.keys = append(n.keys, m.actionKey(a, it.Text))
		}
		// W: this is wrong (or its data is outdated): the feedback panel filled in (16 §2.4)
		if id, mod := it.ID, it.DataMod; id != "" {
			n.keys = append(n.keys, needKey{key: "W", label: T("Report"), run: func(m *model) tea.Cmd { return m.reportNeed(id, mod) }})
		}
		out = append(out, n)
	}
	// by section, stable: within a section the view's order (this run before the last run)
	sort.SliceStable(out, func(i, j int) bool { return out[i].section < out[j].section })
	return out
}

// evIcon is the evidence chip's icon (16 §7, §9.3).
func evIcon(kind string) string {
	switch kind {
	case view.EvDeclared:
		return ic.evDeclared
	case view.EvInferred:
		return ic.evInferred
	case view.EvLog:
		return ic.evLog
	case view.EvCommunity:
		return ic.evCommunity
	case view.EvRule:
		return ic.evRule
	case view.EvCorpus:
		return ic.evCorpus
	}
	return "—"
}

// chipText is the evidence chip as compact text: "≣ declared by the mod · About.xml modDependencies".
func chipText(e *view.Evidence) string {
	if e == nil {
		return ""
	}
	s := evIcon(e.Kind) + " " + e.Label
	if e.Source != "" {
		s += "  " + e.Source
	}
	return s
}

// actionKey binds a shared action to its key (16 §5).
func (m *model) actionKey(a view.Action, text string) needKey {
	k := needKey{key: a.Key, label: a.Label}
	switch a.Kind {
	case view.ActSort:
		k.run = func(m *model) tea.Cmd { return m.listAction(view.ListSort) }
	case view.ActSave:
		k.run = func(m *model) tea.Cmd { return m.listAction(view.ListSave) }
	case view.ActOpenURL:
		k.run = func(m *model) tea.Cmd { return m.open(a.URL) }
	case view.ActLocateDirectory:
		k.run = func(m *model) tea.Cmd {
			var configs []string // Lines: the path, then the Game Configs that move with it
			if len(a.Lines) > 1 {
				configs = a.Lines[1:]
			}
			return m.locateDirectory(a.Refs[0], a.Label, configs)
		}
	case view.ActView:
		if len(a.Argv) >= 2 && a.Argv[0] == "plan" && a.Argv[1] == "cost" {
			k.run = func(m *model) tea.Cmd { return m.startMemoryEstimate(true) }
		} else {
			k.run = func(m *model) tea.Cmd { return m.openInspect(a.Argv) }
		}
	case view.ActProblem, view.ActGameLog, view.ActManageLists: // the TUI has no list management page: its CLI view
		k.run = func(m *model) tea.Cmd { return m.openInspect(a.Argv) }
	case view.ActList:
		k.run = func(m *model) tea.Cmd { m.openPanel(a.Title, strings.Join(a.Lines, "\n")); return nil }
	case view.ActVersionList:
		k.run = func(m *model) tea.Cmd { return m.openVersionWarnings(a) }
	case view.ActReportSuspect: // send for review (16 §4.5): what is sent, then a note and send
		k.run = func(m *model) tea.Cmd { return m.reportSuspect(a.Refs[0]) }
	case view.ActSubscribe: // add a subscription with the Workshop IDs: Steam or SteamCMD, the dry run, enter
		k.run = func(m *model) tea.Cmd { return m.openAdd(strings.Join(a.Refs, " ")) }
	case view.ActFold:
		k.run = func(m *model) tea.Cmd {
			p := &m.prob
			if p.open == nil {
				p.open = map[string]bool{}
			}
			p.open[text] = !p.open[text]
			return nil
		}
	case view.ActChooseDisable, view.ActStandIn:
		k.run = func(m *model) tea.Cmd {
			p := &panel{title: a.Title}
			for _, o := range a.Options {
				p.choices = append(p.choices, o.Label)
			}
			p.onPick = func(m *model, v string) tea.Cmd {
				for i, o := range a.Options {
					if o.Label == v {
						m.doAction(a, i)
					}
				}
				return nil
			}
			m.panel = p
			return nil
		}
	case view.ActRepairLinks:
		k.run = func(m *model) tea.Cmd {
			m.openPanel(a.Label, strings.Join(a.Lines, "\n\n"))
			m.panel.onEnter = func(m *model) tea.Cmd { m.doAction(a, 0); return nil }
			return nil
		}
	default:
		k.run = func(m *model) tea.Cmd {
			if a.Confirm != "" {
				// Not undone with u: press twice (16 §6).
				return m.arm(a.Key, a.Confirm, func(m *model) tea.Cmd { m.doAction(a, 0); return nil })
			}
			m.doAction(a, 0)
			return nil
		}
	}
	return k
}

// doAction runs a data action (view.Do) and shows what it did.
func (m *model) doAction(a view.Action, option int) {
	done, err := view.Do(m.app, a, option)
	m.reload()
	if (a.Kind == view.ActVersionMute || a.Kind == view.ActVersionUnmute) && m.dd != nil && m.st != nil {
		if mod := m.st.Ix.ByID[m.dd.ID]; mod != nil {
			m.dd.Version, _ = view.VersionReason(m.app, m.st, mod)
		}
	}
	switch {
	case errors.Is(err, view.ErrNothing):
		m.say(sayInfo, done)
	case err != nil:
		m.say(sayFail, m.humanize(err.Error()))
	case a.Undo:
		m.say(sayOK, done+Tf(", %s", T("u undoes")))
	default:
		m.say(sayOK, done)
	}
	m.loadProblems()
}

func (m *model) open(u string) tea.Cmd {
	open := m.opts.OpenURL
	if open == nil {
		open = openURL
	}
	if err := open(u); err != nil {
		m.say(sayFail, err.Error())
	} else {
		m.say(sayOK, T("Opened the Workshop page"))
	}
	return nil
}

// listAction is S, w and L (16 §6): it acts at once and says what it did; sort adds "u
// undoes". A refusal says why and opens a panel with the commands that resolve it.
func (m *model) listAction(what string) tea.Cmd {
	if what == view.ListLaunch {
		if c := m.currentLaunchMemory(); c != nil && c.Assessment.RAMSeverity == "severe" {
			return m.confirmMemoryLaunch(c)
		}
	}
	return m.doListAction(what)
}
func (m *model) doListAction(what string) tea.Cmd {
	o := view.Run(m.app, what)
	m.reload()
	m.detailRef = ""
	switch {
	case o.Reset != nil:
		return m.askReset(what, o.Reset)
	case o.Refused != nil:
		m.say(sayFail, o.Text)
		if len(o.Refused) > 1 {
			m.openPanel(listTitle(what), strings.Join(o.Refused, "\n"))
		}
	case len(o.Warnings) > 0:
		m.say(sayWarn, strings.Join(o.Warnings, "  "))
	case o.Undo:
		m.say(sayOK, o.Text+Tf(", %s", T("u undoes")))
	default:
		m.say(sayOK, o.Text)
	}
	return m.requestDetail()
}

// askReset asks which list to save or launch (07 §4.3 "Reset"), the kept one first, and
// goes on with the answer; esc writes nothing.
func (m *model) askReset(what string, r *view.ResetAsk) tea.Cmd {
	m.say(sayInfo, "")
	m.panel = &panel{title: resetTitle(what), lines: []string{r.Title, r.Text},
		choices: []string{r.Keep.Label, r.Use.Label}, onPick: func(m *model, value string) tea.Cmd {
			act := r.Keep
			if value == r.Use.Label {
				act = r.Use
			}
			if _, err := view.Do(m.app, act, 0); err != nil {
				m.say(sayFail, m.humanize(err.Error()))
				return nil
			}
			return m.listAction(what)
		}}
	return nil
}

func resetTitle(what string) string {
	if what == view.ListSave {
		return T("Which list to save?")
	}
	return T("Which list to launch?")
}

// listPreview is the palette's preview the sort / preview saving / preview the launch: the dry run, to read.
func (m *model) listPreview(what string) tea.Cmd {
	out, _ := m.run(what, "--dry-run")
	title := map[string]string{view.ListSort: "Sort preview", view.ListSave: "Preview saving", view.ListLaunch: "Launch preview"}[what]
	m.openPanel(T(title), out)
	return nil
}

// listTitle names a refused whole-list action.
func listTitle(what string) string {
	switch what {
	case view.ListSort:
		return T("Sort")
	case view.ListSave:
		return T("Save")
	}
	return T("Launch")
}

// lastSaveLine is the save the last run loaded and whether it loads with this list (16
// §2.4): "your last save  Landing: content will be lost (2 Mods are not installed…)  archo
// saves show sv:…"; "" none.
func lastSaveLine(v *view.LastSaveView) string {
	if v == nil {
		return ""
	}
	title := v.Title // the last loaded save, or the save or colony chosen on Saves (12 §4.8)
	if title == "" {
		title = T("Your last save")
	}
	l := title + "  " + v.Name + T(": ") + view.Fragment(v.Verdict)
	if len(v.Lines) > 0 {
		l += " (" + strings.Join(v.Lines, "; ")
		if v.More > 0 {
			l += "; " + Tf("and %d more", v.More)
		}
		l += ")"
	}
	if v.Unseen != "" {
		l += " (" + v.Unseen + ")"
	}
	if v.Command != "" {
		l += "  archo " + v.Command
	}
	return l
}

// ---- the screen ----

// needsConclusion is the page's answer and its level (view.Conclusion, 16 §2.4).
func (m *model) needsConclusion() (string, string) {
	p := &m.prob
	c := view.ConclusionIn{Running: m.live != nil && m.live.Running, Checking: m.analyzing || p.reading,
		Never: p.never, Failed: p.failed, Stale: p.stale}
	for _, it := range p.base {
		if it.Counted && it.Into == "" && it.Section <= view.SectionBefore {
			c.Counted++
			c.Start = c.Start || it.Section == view.SectionStart
		}
	}
	if p.lastSave != nil && !p.lastSave.Gone {
		c.Save = p.lastSave.Level
	}
	return view.Conclusion(c)
}

// needsHead is the list's name and the page's conclusion, shown in the context row.
func (m *model) needsHead() string {
	plan := T("The list")
	if m.st != nil && m.st.Plan != nil {
		plan = m.st.Plan.Name
	}
	text, _ := m.needsConclusion()
	return plan + " · " + text // two facts (GitHub #78)
}

// memoryLine is the memory estimate as a status line: whether RAM and VRAM fit (16 §2.4).
// A shortage the system cannot cover is an item of the list.
func (m *model) memoryLine() string {
	a := m.prob.memory
	if a == nil {
		return ""
	}
	mark, text := sOK.Render(markOK), T("RAM and VRAM fit")
	switch {
	case a.RAMSeverity == "severe" || a.VRAMSeverity == "severe":
		mark, text = statusIcon(statusErr), T("Not enough memory")
	case a.RAMSeverity == "warning":
		mark, text = statusIcon(statusWarn), T("RAM is tight")
	case a.VRAMSeverity == "warning":
		mark, text = statusIcon(statusWarn), T("VRAM is tight")
	case a.RAMSeverity == app.RAMWhileRunning:
		mark, text = " ", T("RAM is compared once the game exits")
	case a.RAMSeverity != "ok":
		mark, text = " ", T("Not estimated yet")
	}
	return mark + " " + sDimS.Render(T("Memory")+"  ") + sSecond.Render(text) + sDimS.Render("  archo plan cost")
}

// lastRunMemoryLine is what the game itself used in the last run of a list this size
// (Archo Monitor), muted under the memory line, unless a memory item in the list carries it:
// memory that fits or is tight has no item (16 §2.4; VM round 2026-12-02).
func (m *model) lastRunMemoryLine() string {
	if m.prob.memory == nil {
		return ""
	}
	// a memory item in the list (a severe shortage) already says it (view.MemoryNeed)
	for _, it := range m.prob.base {
		if it.Kind == "memory.capacity" && it.Section == view.SectionStart { // listed (composeNeeds)
			return ""
		}
	}
	if l := view.LastRunMemoryText(m.prob.memory.LastRun); l != "" {
		return "  " + sDimS.Render(l)
	}
	return ""
}

// runLine is the last run in short, or this run while the game runs: its errors and the
// Mods with the most. The game log (l) lists them.
func (m *model) runLine() string {
	p := &m.prob
	if m.live != nil && m.live.Running {
		text := T("No errors this run")
		switch n, w := m.live.Errors, m.live.Warnings; {
		case n == 1:
			text = T("1 error in this run")
		case n > 1:
			text = Tf("%d errors in this run", n)
		case w == 1:
			text = T("1 warning in this run")
		case w > 1:
			text = Tf("%d warnings in this run", w)
		}
		if m.live.Pack != "" {
			text += "  " + Tf("pack %s", m.live.Pack)
		}
		return sOK.Render("●") + " " + sSecond.Render(text)
	}
	if p.run == nil || p.run.Errors == 0 {
		if p.missingLog != "" {
			return ""
		}
		if p.run != nil && p.run.NoRun {
			return sDimS.Render("  " + T("No run of this list on record") + " · " + p.run.Note)
		}
		l := sOK.Render(markOK) + " " + sDimS.Render(T("No errors last run"))
		switch {
		case p.run != nil && p.run.Warnings == 1:
			l = sDimS.Render("  " + T("1 warning last time"))
		case p.run != nil && p.run.Warnings > 1:
			l = sDimS.Render("  " + Tf("%d warnings last time", p.run.Warnings))
		}
		if p.run != nil && p.run.Note != "" {
			l += sDimS.Render("  " + p.run.Note)
		}
		return l
	}
	text := T("1 error last time")
	if p.run.Errors != 1 {
		text = Tf("%d errors last time", p.run.Errors)
	}
	l := statusIcon(statusLog) + " " + sSecond.Render(text)
	if p.run.Note != "" {
		l += sDimS.Render("  " + p.run.Note)
	}
	return l
}

// runModLines are the last run's Mods under its status line (16 §2.4), one line each: the
// Mod, its errors and what they cost the player; the item of the list that causes them
// follows on a line of its own.
func (m *model) runModLines() []string {
	p := &m.prob
	if m.live != nil && m.live.Running || p.run == nil || p.run.Errors == 0 {
		return nil
	}
	var out []string
	mods, more := p.run.Mods, p.run.More
	if len(mods) > view.RunShown {
		more += len(mods) - view.RunShown
		mods = mods[:view.RunShown]
	}
	for _, r := range mods {
		l := "  " + sSecond.Render(r.Name) + sDimS.Render(" ×"+itoa(r.Errors))
		switch {
		case r.Gone:
			l += sDimS.Render("  " + T("No longer in the list"))
		case r.Means != "":
			l += sDimS.Render("  " + r.Means)
		}
		out = append(out, l)
		if r.Cause != nil {
			out = append(out, sDimS.Render("    → "+r.Cause.Text))
		}
	}
	if more > 0 {
		out = append(out, sDimS.Render("  "+Tf("and %d more", more)))
	}
	return out
}

// updatesLine and securityLine are the rail's last two blocks (16 §2.4), always there: what
// changed in the list's Mods and the updates waiting; what the scan of the Mods' code found.
func (m *model) updatesLine() string {
	p := &m.prob
	if p.rail == nil {
		return ""
	}
	u := p.rail.Updates
	var parts []string
	mark := sOK.Render(markOK)
	switch {
	case u.NoScan:
		parts = append(parts, T("Mods not scanned yet"))
	case u.Changed == 0:
		parts = append(parts, T("No changes")+" "+u.Since)
	default:
		t := T("1 mod changed")
		if u.Changed != 1 {
			t = Tf("%d mods changed", u.Changed)
		}
		if u.Attention == 1 {
			t += T(", ") + T("1 to review")
			mark = statusIcon(statusWarn)
		} else if u.Attention > 1 {
			t += T(", ") + Tf("%d to review", u.Attention)
			mark = statusIcon(statusWarn)
		}
		parts = append(parts, t+" "+u.Since)
	}
	switch {
	case u.Pending == 1:
		parts = append(parts, T("1 update waiting"))
	case u.Pending > 1:
		parts = append(parts, Tf("%d updates waiting", u.Pending))
	case u.Checked != "":
		parts = append(parts, Tf("Up to date · checked %s", u.Checked))
	default:
		parts = append(parts, T("Updates not checked yet"))
	}
	return mark + " " + sSecond.Render(T("Mod updates")) + sDimS.Render("  "+strings.Join(parts, " · ")+"  c")
}

func (m *model) securityLine() string {
	p := &m.prob
	if p.rail == nil {
		return ""
	}
	s := p.rail.Security
	found := 0
	for _, it := range p.base {
		if strings.HasPrefix(it.Kind, "security.") && it.Kind != "security.network" && it.Into == "" {
			found++
		}
	}
	left := s.Mods - s.Read
	var parts []string
	mark := sOK.Render(markOK)
	switch {
	case found == 1:
		parts, mark = append(parts, T("1 finding to review")), statusIcon(statusWarn)
	case found > 1:
		parts, mark = append(parts, Tf("%d findings to review", found)), statusIcon(statusWarn)
	case s.Read > 0 && left == 0:
		parts = append(parts, T("no problem found"))
	case s.Read > 0:
		parts, mark = append(parts, T("no problem found so far")), " "
	default:
		mark = " "
	}
	if left == 1 {
		parts = append(parts, T("1 mod not read yet"))
	} else if left > 1 {
		parts = append(parts, Tf("%d mods not read yet", left))
	}
	return mark + " " + sSecond.Render(T("Mod security check")) + sDimS.Render("  "+strings.Join(parts, " · "))
}

// moreLine is the two uncounted groups as one line, which m opens and shuts (16 §2.4).
func (m *model) moreLine() string {
	p := &m.prob
	var parts []string
	// both groups are named also when empty (16 §2.4): then the line is muted, with no key
	if p.restErrors+p.restHints == 0 {
		return "  " + sDimS.Render("0 "+T(view.SectionTitles[view.SectionErrors])+T(", ")+"0 "+T(view.SectionTitles[view.SectionHint]))
	}
	parts = append(parts, statusIcon(statusWarn)+" "+sSecond.Render(itoa(p.restErrors)+" "+T(view.SectionTitles[view.SectionErrors])))
	parts = append(parts, statusIcon(statusHint)+" "+sSecond.Render(itoa(p.restHints)+" "+T(view.SectionTitles[view.SectionHint])))
	word := T("show")
	if p.more {
		word = T("hide")
	}
	return "  " + strings.Join(parts, sDimS.Render(T(", "))) + sDimS.Render("   m "+word)
}

// needLines draws Can it run: the status lines, the groups with their items, and the line
// that opens what is not counted; the selected item shows its keys.
func (m *model) needLines(n int) []string {
	p := &m.prob
	w := m.w
	items := p.items
	// the conclusion is the context row's (needsHead) when it fits there beside the page
	// actions; otherwise it opens the body. Then one line per status block.
	var out []string
	if lead, _ := m.needsLayout(); !lead {
		for _, l := range wrap(m.needsHead(), w-2) {
			out = append(out, "  "+sText.Render(l))
		}
		out = append(out, "")
	}
	if l := lastSaveLine(p.lastSave); l != "" {
		out = append(out, "  "+sSecond.Render(fit(l, w-2)))
	}
	for _, l := range []string{m.memoryLine(), m.lastRunMemoryLine(), m.runLine()} {
		if l != "" {
			out = append(out, "  "+width.Truncate(l, max(w-2, 0), "…"))
		}
	}
	// the last run's Mods, when the terminal has the rows for them beside the list
	if n >= 20 {
		for _, l := range m.runModLines() {
			out = append(out, "  "+width.Truncate(l, max(w-2, 0), "…"))
		}
	}
	if p.missingLog != "" && (p.run == nil || p.run.Errors == 0) {
		for _, line := range wrap(p.missingLog, w-2) {
			out = append(out, "  "+sSecond.Render(line))
		}
	}
	if len(out) > 0 && out[len(out)-1] != "" {
		out = append(out, "")
	}
	more := m.moreLine()
	if len(items) == 0 {
		out = append(out, "  "+sOK.Render(markOK)+" "+sSecond.Render(fit(T("Nothing to fix in this list"), w-4)))
		if more != "" {
			out = append(out, "", more)
		}
		if away := m.elsewhereLines(w); len(away) > 0 {
			out = append(append(out, ""), away...)
		}
		return out
	}
	p.cursor = max(0, min(p.cursor, len(items)-1))
	var rows []needRow
	sec := -1
	for i, it := range items {
		if it.section != sec {
			// the line that opens the uncounted groups stands between the counted and them
			if more != "" && it.section > view.SectionBefore && sec <= view.SectionBefore {
				if sec >= 0 {
					rows = append(rows, needRow{"", -1})
				}
				rows = append(rows, needRow{more, -1})
				more = ""
			}
			if sec >= 0 || len(rows) > 0 {
				rows = append(rows, needRow{"", -1})
			}
			sec = it.section
			rows = append(rows, needRow{m.sectionHead(sec, w), -1}) // its number in the cursor's slot (16 §7)
		}
		rows = m.needItemRows(rows, it, i, i == p.cursor)
	}
	if more != "" {
		rows = append(rows, needRow{"", -1}, needRow{more, -1})
	}
	// what this page leaves to another: faint lines at the end (16 §2.4)
	if away := m.elsewhereLines(w); len(away) > 0 {
		rows = append(rows, needRow{"", -1})
		for _, l := range away {
			rows = append(rows, needRow{l, -1})
		}
	}
	// keep the selected item in view
	first, last := -1, 0
	for i, r := range rows {
		if r.item == p.cursor {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	first = max(first, 0)
	page := max(n-len(out), 1)
	if first < p.off {
		p.off = max(first-1, 0)
	}
	if last >= p.off+page {
		p.off = last - page + 1
	}
	for i := p.off; i < len(rows) && len(out) < n; i++ {
		out = append(out, rows[i].text)
	}
	return out
}

// needRow is a line of the Problems page and the item it belongs to (-1: none).
type needRow struct {
	text string
	item int
}

// needItemRows appends the lines of item i: its text, the also lines, the open parts,
// the evidence chip and, when selected, its keys.
func (m *model) needItemRows(rows []needRow, it need, i int, sel bool) []needRow {
	p := &m.prob
	icon := statusIcon(it.status)
	if it.dim && it.status != statusHint || it.status == statusNone {
		icon = " "
	}
	st := sText
	if it.dim {
		st = sDimS
	}
	var keys []string
	for _, k := range it.keys {
		keys = append(keys, k.key+" "+k.label)
	}
	hint := strings.Join(keys, "   ")
	tw := m.w - 6
	lines := wrap(it.text, tw)
	for j, l := range lines {
		lead := "    "
		if j == 0 {
			lead = "  " + icon + " "
			if sel {
				lead = "  " + sAccent.Render(markSel) + " "
			}
		}
		s := st
		if sel {
			s = sSel
		}
		rows = append(rows, needRow{lead + s.Render(fit(l, tw)), i})
	}
	for _, a := range it.also {
		for _, l := range wrap(a, tw-2) {
			rows = append(rows, needRow{"    " + sDimS.Render("+ "+fit(l, tw-2)), i})
		}
	}
	if it.fold && p.open[it.text] {
		for _, part := range it.parts {
			for j, l := range wrap(part, tw-2) {
				lead := "    " + sDimS.Render("–") + " "
				if j > 0 {
					lead = "      "
				}
				rows = append(rows, needRow{lead + sSecond.Render(fit(l, tw-2)), i})
			}
		}
	}
	if c := chipText(it.evidence); c != "" {
		rows = append(rows, needRow{"    " + sDimS.Render(fit(c, tw)), i})
	}
	if sel && hint != "" {
		for _, l := range wrap(hint, tw) {
			rows = append(rows, needRow{"    " + sSecond.Render(fit(l, tw)), i})
		}
	}
	return rows
}

// sectionHead is a section's heading: its title and its count (16 §2.4).
func (m *model) sectionHead(sec, w int) string {
	n := 0
	hintsOnly := true
	for _, it := range m.prob.items {
		if it.section == sec {
			if it.counted {
				n++
			}
			if it.status != statusHint {
				hintsOnly = false
			}
		}
	}
	title := T(view.SectionTitles[sec])
	if hintsOnly && sec != view.SectionHint {
		title = T("Suggestions") // only hints: not a red heading
	}
	// its number among the sections shown: 1–4 jump to it (16 §3.5)
	num := itoa(m.sectionNumber(sec)) + " "
	head := sDimS.Render(num) + sHead.Render(title)
	switch {
	case sec == view.SectionStart && !hintsOnly:
		head = sDimS.Render(num) + sErrB.Render(title)
	case sec == view.SectionHint:
		// worth knowing is RimArcho's own knowledge: the accent, not dimmed
		head = sDimS.Render(num) + sSel.Render(title)
	}
	used := width.StringWidth(num + title)
	add := func(s string, st lipgloss.Style) {
		s = width.Truncate(s, max(w-used, 0), "…")
		head += st.Render(s)
		used += width.StringWidth(s)
	}
	if n > 0 {
		add("  ", sDimS)
		add(itoa(n), sText)
	}
	return head
}

// elsewhereLines are the faint closing lines: what is handled on another page, and where.
func (m *model) elsewhereLines(w int) []string {
	// under the list, as in the window: Mod updates and the security check, always there
	var out []string
	for _, l := range []string{m.updatesLine(), m.securityLine()} {
		if l != "" {
			out = append(out, "  "+width.Truncate(l, max(w-2, 0), "…"))
		}
	}
	for _, e := range m.prob.elsewhere {
		out = append(out, "  "+sDimS.Render(fit("→ "+e.Text, w-2)))
	}
	return out
}

// sectionNumber is a section's number among the sections shown (1 first).
func (m *model) sectionNumber(sec int) int {
	n, last := 0, -1
	for _, it := range m.prob.items {
		if it.section != last {
			n, last = n+1, it.section
		}
		if it.section == sec {
			return n
		}
	}
	return n
}

// sectionGo moves the cursor to the first item of the n-th section shown.
func (m *model) sectionGo(n int) {
	k, last := 0, -1
	for i, it := range m.prob.items {
		if it.section != last {
			k, last = k+1, it.section
			if k == n {
				m.prob.cursor = i
				return
			}
		}
	}
}

// sectionStep moves the cursor to the first item of the previous / next section.
func (m *model) sectionStep(d int) {
	p := &m.prob
	if p.cursor >= len(p.items) {
		return
	}
	sec := p.items[p.cursor].section
	if d > 0 {
		for i, it := range p.items {
			if it.section > sec {
				p.cursor = i
				return
			}
		}
		return
	}
	prev := -1
	for _, it := range p.items {
		if it.section < sec {
			prev = it.section
		}
	}
	for i, it := range p.items {
		if it.section == prev {
			p.cursor = i
			return
		}
	}
}

// autoFix is F, fix automatically (16 §2.4, §5): the required mods that are installed get enabled and
// the list is sorted again, one undo step.
func (m *model) autoFix() tea.Cmd {
	if view.AutoFixCount(m.prob.base) == 0 {
		m.say(sayInfo, T("Nothing to fix automatically"))
		return nil
	}
	if m.verb(view.CompleteDependencies(m.app)) {
		m.prob.loaded = false
		m.say(sayOK, m.status+Tf(", %s", T("u undoes")))
		return m.ensureProblems()
	}
	return nil
}

// needsKey: Can it run's page keys. The selected item's keys never reach it: key() asks
// needItemKey first, once, before the global and the page keys.
func (m *model) needsKey(s string) tea.Cmd {
	p := &m.prob
	switch s {
	case "left":
		m.sectionStep(-1)
		return nil
	case "right":
		m.sectionStep(1)
		return nil
	case "1", "2", "3", "4":
		m.sectionGo(int(s[0] - '0'))
		return nil
	case "up", "k":
		p.cursor = max(p.cursor-1, 0)
		return nil
	case "down", "j":
		p.cursor = min(p.cursor+1, max(len(p.items)-1, 0))
		return nil
	case "pgup":
		p.cursor = max(p.cursor-10, 0)
		return nil
	case "pgdown":
		p.cursor = min(p.cursor+10, max(len(p.items)-1, 0))
		return nil
	case "home", "g":
		p.cursor = 0
		return nil
	case "end", "G":
		p.cursor = max(len(p.items)-1, 0)
		return nil
	case "m": // what is not counted: show or hide (16 §2.4)
		p.more = !p.more
		m.composeNeeds()
		return nil
	case "A":
		return m.startAnalyze()
	case "F":
		return m.autoFix()
	case "c": // updates, from any page (16 §3.5)
		return m.openChangesOf("", "")
	case "l":
		return m.chooseLog()
	}
	if s == "u" || s == "ctrl+z" { // undo what an item or F just did, as in the window
		m.act(T("Undid the last change"), "undo")
		m.prob.loaded = false
		return m.ensureProblems()
	}
	return nil
}

// needItemKey runs the selected item's action for the key, if it has one. key() calls it
// before the global keys (except itemlessKeys) and the page keys (needsKey), so the item's
// keys come first: its R (an enabled Mod replaces it, repair the links,
// unhide) is not a rescan (VM 2026-11-10: R did nothing on Can it run).
func (m *model) needItemKey(s string) (tea.Cmd, bool) {
	p := &m.prob
	if s == " " {
		s = "space"
	}
	if p.cursor < len(p.items) {
		for _, k := range p.items[p.cursor].keys {
			if k.key == s {
				return k.run(m), true
			}
		}
	}
	return nil, false
}

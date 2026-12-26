package tui

import (
	"errors"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The ops of a row, the same on the editor and Mod library (16 §3.5, §8.5, view.OpTable): each
// op code has one runner here, so a key, the row menu and Mod library's detail all run the same.

// library is the library as of the board's build (the editor's rows ask it for their copy's
// version and disk ops).
func (m *model) library() *app.Library {
	if m.libCache != nil && m.libAt == m.boardSeq {
		return m.libCache
	}
	lib, err := m.app.Library()
	if err != nil {
		m.say(sayFail, m.humanize(err.Error()))
		return nil
	}
	m.libCache, m.libAt = lib, m.boardSeq
	return lib
}

// editorOps are the op codes of the editor's cursor row.
func (m *model) editorOps() []string {
	it := m.current()
	if it == nil {
		return nil
	}
	if it.id == "" {
		if m.focus == cActive {
			return []string{view.OpDisable} // a list entry with no installed mod
		}
		return nil
	}
	return view.RowOps(m.library(), it.id, view.Column(m.focus))
}

// runEditorOp runs an op on the editor's object (the selection, else the cursor's row).
func (m *model) runEditorOp(code string) tea.Cmd {
	sel := m.selection()
	if len(sel) == 0 {
		return nil
	}
	switch code {
	case view.OpEnable, view.OpDisable, view.OpPutBack:
		return m.space()
	case view.OpEnableAt, view.OpMoveTo:
		return m.openPos(nil)
	case view.OpStage:
		return m.stageKey()
	case view.OpSwap:
		if it := m.current(); it != nil && it.id != "" {
			m.act(Tf("Switched the version of %s", it.name), "swap", it.ref)
		}
		return m.requestDetail()
	case view.OpRotate: // the menu's "next copy" (GitHub #71); the window's ] and [
		var ids []string
		for _, it := range sel {
			if it.id != "" {
				ids = append(ids, it.id)
			}
		}
		r, err := view.Rotate(m.app, m.st, ids, false)
		m.reload()
		if err != nil {
			m.say(sayFail, m.humanize(err.Error()))
		} else {
			m.say(sayOK, r.Text)
		}
		return m.requestDetail()
	case view.OpTags:
		return m.tagKey()
	case view.OpNote:
		return m.noteKey()
	case view.OpFolder:
		if it := m.current(); it != nil {
			return m.openFolderOf(it.id)
		}
		return nil
	case view.OpOptions:
		if it := m.current(); it != nil {
			return m.modOptionsOf(it.id)
		}
		return nil
	case view.OpLinked:
		if it := m.current(); it != nil {
			return m.showLinkOf(it.id)
		}
		return nil
	case view.OpWorkshop, view.OpSteam, view.OpSteamVerify, view.OpTools, view.OpLocalTools:
		if it := m.current(); it != nil {
			if code == view.OpSteamVerify {
				return m.verifySteamCopy(m.workshopOf(it.id))
			}
			if code == view.OpTools || code == view.OpLocalTools {
				return m.workshopTools(m.workshopOf(it.id), code == view.OpLocalTools)
			}
			return m.openWorkshopPage(m.workshopOf(it.id), code == view.OpSteam)
		}
		return nil
	}
	return m.libOp(code, refsOf(sel), named(sel))
}

// libOp runs an op of the version and disk groups (and the plan ops of Mod library) on copies:
// one that changes files shows its dry run first and runs on enter (16 §6).
func (m *model) libOp(code string, refs []string, what string) tea.Cmd {
	o := view.OpOf(code)
	if o.Code == "" {
		m.say(sayFail, "unknown op "+code)
		return nil
	}
	if !o.Confirm {
		return m.libDo(code, refs)
	}
	run := code
	if code == view.OpPin { // the window's remembered destination (07 §5.2), else the backup library
		if k := view.BackupKind(m.app); k != "" {
			run = k
		}
	}
	p, err := view.LibPreview(m.app, run, refs)
	if err != nil {
		m.say(sayFail, m.humanize(err.Error()))
		return nil
	}
	pn := &panel{title: o.Label + "  " + what, lines: append([]string{}, p.Lines...)}
	if p.Apply {
		pn.lines = append(pn.lines, "", Tf("enter: %s · esc: cancel", o.Label))
		pn.onEnter = func(m *model) tea.Cmd { return m.libDo(run, refs) }
	} else {
		pn.lines = append(pn.lines, "", T("Not available now · esc goes back"))
	}
	m.panel = pn
	return nil
}

// libDo runs a library action and says what it did; Steam out of reach opens the pages.
// The subscription actions (check for updates, update, remove subscription) are background tasks, as in the window
// (16 §2.16).
func (m *model) libDo(code string, refs []string) tea.Cmd {
	if code == view.OpSubCheck || code == view.OpSubUpdate || code == view.OpSubRemove {
		var names []string
		for _, ref := range refs {
			name := ref
			if m.st != nil {
				if mod, err := m.st.Ix.ResolveOne(ref); err == nil {
					name = mod.DisplayName()
				}
			}
			names = append(names, name)
		}
		m.clearSel()
		return m.submitLane(code, refs, names)
	}
	t, err := view.LibDo(m.app, code, refs)
	var pages *view.OpenPages
	if errors.As(err, &pages) {
		for _, u := range pages.URLs {
			m.open(u)
		}
		t, err = pages.Msg, nil
	}
	m.reload()
	m.clearSel()
	if m.tab == tabLibrary {
		m.loadLibrary()
	}
	if err != nil {
		m.say(sayFail, m.humanize(err.Error()))
		return nil
	}
	m.say(sayOK, t)
	return m.requestDetail()
}

// delKey is Del: unsubscribe, remove the subscription or delete, whichever the row has
// (16 §3.5, §2.9).
func (m *model) delKey(ops []string, run func(code string) tea.Cmd) tea.Cmd {
	for _, c := range ops {
		if c == view.OpUnsub || c == view.OpDelete || c == view.OpSubRemove {
			return run(c)
		}
	}
	m.say(sayInfo, T("Nothing to unsubscribe or recycle here"))
	return nil
}

// noteKey is n in the editor: the mod's own note (the Lineage's, 16 §4.1).
func (m *model) noteKey() tea.Cmd {
	it := m.current()
	if it == nil || it.id == "" || m.st == nil {
		return nil
	}
	mod := m.st.Ix.ByID[it.id]
	if mod == nil {
		return nil
	}
	ref, name := it.ref, it.name
	m.prompt = &prompt{label: Tf("Note on %s", name) + ": ", text: mod.Note, submit: func(m *model, text string) tea.Cmd {
		msg, err := view.SetModNote(m.app, ref, text)
		m.reload()
		if err != nil {
			m.say(sayFail, m.humanize(err.Error()))
			return nil
		}
		m.say(sayOK, msg)
		return m.requestDetail()
	}}
	return nil
}

// selectAll is ctrl+a: every row the focused list shows.
func (m *model) selectAll() tea.Cmd {
	c := m.col()
	for _, vi := range c.view {
		if id := c.items[vi].id; id != "" {
			m.marked[id] = true
		}
	}
	m.sel = selRange{}
	return nil
}

// ---- pages ----

// navKeys: shift+1…8 are the sidebar's entries (16 §3.5); a terminal sends them as the
// characters of the US layout.
var navKeys = map[string]int{"!": 1, "@": 2, "#": 3, "$": 4, "%": 5, "^": 6, "&": 7, "*": 8}

// goPage opens the n-th sidebar entry: Start Can it run game log Lists pack Mod library Texture optimisation Games.
func (m *model) goPage(n int) tea.Cmd {
	cmd := m.goPageOf(n)
	if m.panel != nil && m.panel.nav == 0 {
		m.panel.nav = n // a page the TUI shows as a panel (game log, packs, textures, games)
	}
	return cmd
}

func (m *model) goPageOf(n int) tea.Cmd {
	m.full, m.insp, m.panel = false, nil, nil
	switch n {
	case 1:
		return m.openHome()
	case 2:
		m.tab = tabProblems
		return m.ensureProblems()
	case 3:
		return m.palRun("log")(m)
	case 4:
		m.tab = tabList
		return m.requestDetail()
	case 5:
		return m.palRun("packs")(m)
	case 6:
		return m.openLibrary()
	case 7:
		return m.texturesPanel()
	case 8:
		return m.chooseEnv()
	}
	return nil
}

// subPage is tab / shift+tab: the next page under the same sidebar entry (Mod library › All →
// updates → add a subscription → Search files; the plans under list, which opens that plan).
func (m *model) subPage(d int) tea.Cmd {
	switch m.tab {
	case tabLibrary:
		if d < 0 {
			return m.openSearch()
		}
		return m.openChangesOf("", "")
	case tabSearch:
		if d < 0 {
			return m.openAdd("")
		}
		return m.openLibrary()
	case tabChanges:
		if d < 0 {
			return m.openLibrary()
		}
		return m.openAdd("")
	case tabList:
		rows, err := view.PlanRows(m.app)
		if err != nil || len(rows) < 2 {
			m.say(sayInfo, T("Only one list · P makes another"))
			return nil
		}
		at := 0
		for i, r := range rows {
			if r.Open {
				at = i
			}
		}
		return m.openPlan(rows[(at+d+len(rows))%len(rows)].ID)
	}
	return nil
}

// pageName names the screen shown as the GUI names its pages, for `?` (view.KeyHelp) and
// the palette's page commands (view.PageCommands).
func (m *model) pageName() string {
	switch m.tab {
	case tabList:
		return view.EditorPage
	case tabProblems:
		return "needs"
	case tabLibrary:
		return view.LibraryPage
	case tabChanges:
		return view.ChangesPage
	case tabSubscribe:
		return view.SubscribePage
	case tabSearch:
		return view.PageSearch
	case tabRules:
		return view.RulesPage
	case tabHome:
		return "home"
	}
	return "other"
}

// helpPage is `?`: the keys of the page shown (view.KeyHelp).
func (m *model) helpPage() tea.Cmd {
	rows := view.KeyHelp(m.pageName(), true)
	w := 0
	for _, r := range rows {
		w = max(w, width.StringWidth(r.Keys))
	}
	var b strings.Builder
	b.WriteString(T("Arrows only move. Keys that change things act at once, and u undoes.") + "\n\n")
	for _, r := range rows {
		b.WriteString(width.FillRight(r.Keys, w+3) + r.What + "\n")
	}
	if errors.Is(m.loadErr, app.ErrNoEnv) {
		// the first-run guide's choices, which the TUI leaves to the command line (16 §9)
		b.WriteString("\n" + T("Before the first scan, from a terminal:") + "\n")
		for _, r := range [][2]string{
			{"archo config set ui.lang zh", T("Language (auto follows the system)")},
			{"archo config set updates.auto off", T("No update checks and no community data")},
			{"archo config set monitor.default off", T("No Archo Monitor in new lists")},
			{"archo config set network.fallback on|off", T("GitHub fallback and diagnostics")},
			{"archo config set facts.share on|off", T("Share public Mod facts")},
		} {
			b.WriteString("  " + width.FillRight(r[0], 42) + r[1] + "\n")
		}
	}
	m.openPanel(T("All keys"), b.String())
	return nil
}

package tui

import (
	"errors"
	"fmt"
	"runtime/debug"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// idleAfter is how long the TUI waits without input before returning freed memory to the
// OS, so the resident size stays near the live heap while idle (16 §3.5 T5).
const idleAfter = 2 * time.Second

// idleAgain: while the TUI stays idle it returns freed memory again this often. The live
// poll (every two seconds, not input) keeps allocating, and Go's scavenger gives the pages
// back slowly: after one release at the start of a quiet spell the resident size crept up
// to 88 MB in nine quiet minutes (release VM round 2026-12-14, V2 S9; target 80 MB).
const idleAgain = time.Minute

// freeOSMemory is debug.FreeOSMemory (tests count the calls).
var freeOSMemory = debug.FreeOSMemory

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if t, ok := msg.(idleTick); ok {
		if t.seq != m.idleSeq {
			return m, nil // input came since: its own tick is on the way
		}
		freeOSMemory()
		return m, tea.Tick(idleAgain, func(time.Time) tea.Msg { return idleTick{t.seq} })
	}
	if _, ok := msg.(liveTick); ok {
		// Not input: the idle countdown goes on.
		if m.uninstallRun == nil {
			m.pollLive()
		}
		return m, tea.Batch(liveNext(), m.navRefresh()) // an outside switch moved the ► mark
	}
	m.idleSeq++
	seq := m.idleSeq
	next := tea.Tick(idleAfter, func(time.Time) tea.Msg { return idleTick{seq} })
	mm, cmd := m.update(msg)
	return mm, tea.Batch(cmd, next, m.navRefresh())
}

// update handles one message, then brings Can it run's items up to date when the database
// changed (an edit, a rule, an answer), so View only draws what is held (16 §9.6: drawing
// reads nothing).
func (m *model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	mm, cmd := m.handle(msg)
	// the player looks at a check while Can it run is open: a terminal does not say which
	// window has the focus
	m.app.Pace.Look(m.tab == tabProblems)
	if m.uninstallRun != nil || m.app.Uninstalled { // the run removes what Can it run reads
		return mm, cmd
	}
	return mm, tea.Batch(cmd, m.problemCounts())
}

func (m *model) handle(msg tea.Msg) (tea.Model, tea.Cmd) {
	defer m.fsLeft() // leaving Search files stops its search (16 §3.1 rule 9)
	if m.uninstallRun != nil {
		return m, m.handleUninstalling(msg)
	}
	if cmd, done := m.handleWork(msg); done {
		return m, cmd
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		for k := range m.cols {
			m.cols[k].scroll(m.rowsShown() - 1)
		}
		return m, m.requestDetail()
	case detailTick:
		if msg.seq == m.detailSeq {
			var data tea.Cmd
			if it := m.current(); it != nil && it.id != "" && (m.dd == nil || m.dd.ID != it.id) {
				data = m.loadData(it.id, false, false)
			}
			return m, tea.Batch(m.loadDetail(), data)
		}
		return m, nil
	case detailDataMsg:
		return m, m.onDetailData(msg.d)
	case fetchTick:
		return m, m.onFetchTick(msg.id)
	case fullSecsMsg:
		if it := m.current(); it != nil && it.id == msg.s.id {
			m.fsecs = msg.s
		}
		return m, nil
	case detailMsg:
		m.onDetailLines(msg)
		return m, nil
	case tea.KeyMsg:
		return m, m.key(msg)
	case tea.MouseMsg:
		return m, m.mouse(msg)
	}
	return m, nil
}

// handleUninstalling handles a message during the uninstall run: only its steps, keys and
// the window size; other work's results wait for the end of the run (onUninstall).
func (m *model) handleUninstalling(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case uninstallStepMsg, uninstallDoneMsg:
		return m.onUninstall(msg)
	case tea.KeyMsg:
		return m.key(msg)
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.MouseMsg: // the mouse does nothing during the run
	default:
		// Other work's results wait for the end of the run (onUninstall).
		m.uninstallRun.held = append(m.uninstallRun.held, msg)
	}
	return nil
}

// handleWork handles the results of background work: measurements, sends, tasks, scans,
// commands, updates and checks; done is false for the other messages.
func (m *model) handleWork(msg tea.Msg) (cmd tea.Cmd, done bool) {
	switch msg := msg.(type) {
	case memoryMeasuredMsg:
		m.memoryMeasured(msg)
		if msg.err == nil && m.tab == tabHome && m.panel == nil {
			return m.openHome(), true
		}
		return nil, true
	case suspectSentMsg:
		m.suspectSent(msg)
		return nil, true
	case feedbackSentMsg:
		if msg.err != nil {
			m.say(sayFail, msg.err.Error())
		} else {
			m.say(sayOK, Tf("Sent as #%d", msg.sent.Number)+"  "+msg.sent.URL)
		}
		return nil, true
	case automaticDoneMsg:
		m.automaticDone(msg)
		return nil, true
	case steamSignInMsg:
		m.say(sayWarn, view.SteamCMDPasswordHint())
		return nil, true
	case taskEndedMsg:
		return m.taskEnded(msg.t), true
	case bgMsg:
		return msg.apply(m), true
	case fsTickMsg:
		if m.fs.running && msg.seq == m.fs.seq {
			m.fsPoll()
			if m.fs.running {
				return fsNext(msg.seq), true
			}
		}
		return nil, true
	case addTick:
		if m.tab == tabSubscribe && msg.seq == m.add.seq {
			return m.recognise(), true
		}
		return nil, true
	case scanDoneMsg:
		return m.scanDone(msg), true
	case cmdDoneMsg:
		return m.cmdDone(msg), true
	case selfStepMsg, selfDoneMsg:
		return m.onSelfUpdate(msg), true
	case analyzeLineMsg, analyzeDoneMsg, refsDoneMsg:
		return m.analyzeMsg(msg), true
	}
	return nil, false
}

// automaticDone says what an automatic download changed.
func (m *model) automaticDone(msg automaticDoneMsg) {
	if msg.kind == "data" {
		m.app.DropCommunityData()
	}
	if notice := view.AutomaticNotice(m.app, msg.before, msg.after); notice != "" {
		kind := sayOK
		if msg.kind == "session" {
			kind = sayWarn
		}
		m.say(kind, notice)
	}
}

// scanShown reads the open tab's own rows again after a scan.
func (m *model) scanShown() {
	if m.tab == tabChanges {
		m.loadChanges()
	}
	if m.tab == tabLibrary {
		m.loadLibrary()
	}
}

// scanDone reloads after a scan and says how it went.
func (m *model) scanDone(msg scanDoneMsg) tea.Cmd {
	m.scanning = false
	m.tasks.scanning.Store(false)
	warning := view.ScanWarning(msg.out)
	if msg.err != nil {
		m.tasks.finish(m.taskList(), m.tasks.scanTask, errors.New(strings.TrimSpace(firstLine(msg.out)+" "+msg.err.Error())), "")
	} else if warning != "" {
		m.taskList().Finish(m.tasks.scanTask, app.TaskPartial, warning)
	} else {
		m.tasks.finish(m.taskList(), m.tasks.scanTask, nil, T("Scan complete"))
	}
	m.tasks.scanTask = ""
	m.reload()
	m.detailRef = ""
	if msg.err != nil {
		m.openPanel(T("Scan failed"), msg.out+"\n"+view.ErrorText(msg.err.Error()))
	} else {
		if warning != "" {
			m.say(sayWarn, warning)
		} else {
			m.say(sayOK, m.scanSummary())
		}
		m.scanShown()
	}
	return m.requestDetail()
}

// scanSummary: "scan complete · 12 changes" (16 §2.9); the CLI line keeps the scan id.
func (m *model) scanSummary() string {
	if m.changes > 0 {
		return T("Scan complete") + "  " + view.ChangeSummary(m.lastEvents) + "  " + T("c shows them")
	}
	return T("Scan complete · no changes")
}

// noGameKey: the keys while no Game Config loads (no game added yet, or the current one
// fails to open). The screen says what to do; only quit, help, the command line (to add a
// game) and E (another Game Config) work, and every other key says why it does nothing.
func (m *model) noGameKey(s string) tea.Cmd {
	switch s {
	case "q":
		m.quitting = true
		return tea.Quit
	case "?":
		return m.helpPage()
	case ":":
		return m.openCmdLine()
	case "E":
		return m.chooseEnv()
	case "enter":
		if errors.Is(m.loadErr, app.ErrNoEnv) && len(m.detected) > 0 {
			return m.addDetected()
		}
	}
	if errors.Is(m.loadErr, app.ErrNoEnv) {
		m.say(sayInfo, T("No game added yet."))
	} else {
		m.say(sayFail, m.humanize(m.loadErr.Error()))
	}
	return nil
}

// addDetected adds every game the empty screen lists (env add --detected for each) and
// reads their Mods, one scan after another (16 §9).
func (m *model) addDetected() tea.Cmd {
	if m.scanning {
		return nil
	}
	games := startable(m.detected)
	if len(games) == 0 {
		m.say(sayInfo, T("None of them has the game's program. Choose a game folder with archo env add <name> --game <dir>."))
		return nil
	}
	names, err := view.AddGames(m.app, games)
	if err != nil {
		m.say(sayFail, m.humanize(err.Error()))
		return nil
	}
	m.detected = nil
	m.reload()
	m.scanning = true
	m.tasks.scanning.Store(true)
	m.tasks.scanTask = m.tasks.begin(m.taskList(), view.TaskScan, strings.Join(names, ", "), nil)
	m.say(sayBusy, T("Scanning…"))
	scan := m.opts.Scan
	return func() tea.Msg {
		var outs []string
		for _, n := range names {
			out, err := scan(n)
			if err != nil {
				return scanDoneMsg{out: strings.Join(append(outs, out), "\n"), err: err}
			}
			outs = append(outs, out)
		}
		return scanDoneMsg{out: strings.Join(outs, "\n")}
	}
}

// itemlessKeys are the global keys a Can it run item can never take: quit, help and the
// command line.
var itemlessKeys = map[string]bool{"q": true, "?": true, ":": true}

func (m *model) key(k tea.KeyMsg) tea.Cmd {
	s := keyName(k) // an input method's full-width punctuation as the US key (imekeys.go)
	if m.uninstallRun != nil {
		if s == "ctrl+c" || s == "q" || s == "esc" {
			m.say(sayBusy, T("Uninstalling. RimArcho can close once it finishes."))
		}
		return nil
	}
	if s == "ctrl+c" || (m.app.Uninstalled && m.panel == nil) {
		m.quitting = true // after an uninstall nothing else runs
		return tea.Quit
	}
	if m.prompt == nil && !m.editing && m.pos == nil {
		m.status, m.sayKind = "", sayNone // the status line lasts until the next key
	}
	placed := m.placed // "m changes it" holds for the next key only (16 §3.5)
	m.placed = nil
	if a := m.armed; a != nil {
		m.armed = nil
		if s == a.key || (a.key == "space" && s == " ") {
			return a.run(m)
		}
		m.say(sayInfo, T("cancelled"))
		return nil
	}
	if cmd, done := m.modalKey(k, s); done {
		return cmd
	}
	if m.loadErr != nil {
		return m.noGameKey(s) // nothing below has a list or a Game Config to act on
	}
	if m.tab == tabProblems && !itemlessKeys[s] {
		// Can it run: the selected item's keys come before the global and the page keys
		// (needsKey does not look at them)
		if cmd, ok := m.needItemKey(s); ok {
			return cmd
		}
	}
	if cmd, done := m.globalKey(s); done {
		return cmd
	}
	if n, ok := navKeys[s]; ok && !(m.tab == tabList && m.detailFocus) {
		return m.goPage(n)
	}
	if cmd, done := m.subPageKey(k, s); done {
		return cmd
	}
	if m.detailFocus {
		if cmd, ok := m.detailKey(s); ok {
			return cmd
		}
	}
	if m.histActive() {
		if cmd, ok := m.histKey(s); ok {
			return cmd
		}
	}
	if s == "m" {
		return m.openPos(placed)
	}
	return m.listKey(s)
}

// modalKey gives the key to what has it first: the command line, a menu, the palette,
// a bar, a prompt, a panel, a typing box or the full detail; done is false when none has.
func (m *model) modalKey(k tea.KeyMsg, s string) (cmd tea.Cmd, done bool) {
	switch {
	case m.cmdOn:
		return m.cmdKey(k), true
	case m.menu != nil:
		return m.menuKey(s), true
	case m.pal != nil:
		return m.paletteKey(k), true
	case s == "ctrl+k" && m.prompt == nil && !m.editing && m.pos == nil && m.loadErr == nil:
		m.panel, m.insp, m.tags = nil, nil, nil
		return m.openPalette(), true
	case m.tags != nil:
		return m.tagBarKey(k), true
	case m.pos != nil:
		return m.posKey(k), true
	case m.prompt != nil:
		return m.promptKey(k), true
	case m.panel != nil && m.panel.nav > 0 && navKeys[s] > 0 && m.panel.keys[s] == nil:
		// a page the TUI shows as a panel (game log's chooser, packs, textures, games) is a
		// page: shift+1…8 leave it as they leave any other page (16 §3.5)
		return m.goPage(navKeys[s]), true
	case m.panel != nil:
		return m.panelKey(s), true
	case m.insp != nil && s != "?":
		return m.inspectKey(s), true
	case m.editing:
		return m.filterKey(k), true
	case m.tab == tabSubscribe:
		return m.addKey(k), true // letters go into the paste box
	case m.fsTyping():
		return m.fsTypeKey(k), true // letters go into the box
	case m.rulesTyping():
		return m.rulesKey(k), true // the rule's form
	case m.tab == tabChanges && k.Paste:
		return m.openAdd(string(k.Runes)), true // a pasted address goes to add a subscription (16 §2.9 ctrl+v)
	case (m.tab == tabList || m.tab == tabLibrary) && m.curBar().typing:
		return m.barTypeKey(k), true
	case (m.tab == tabList || m.tab == tabLibrary) && m.curBar().open:
		return m.barOpenKey(k), true
	case m.full && s != "?":
		return m.fullKey(s), true
	}
	return nil, false
}

// globalKey handles the keys every page has; done is false for the others.
func (m *model) globalKey(s string) (cmd tea.Cmd, done bool) {
	switch s {
	case "q":
		m.quitting = true
		return tea.Quit, true
	case "?":
		return m.helpPage(), true
	case ":":
		return m.openCmdLine(), true
	case "E":
		return m.chooseEnv(), true
	case "P":
		return m.choosePlan(), true
	case "R":
		return m.startScan(), true
	case "tab":
		return m.subPage(1), true
	case "shift+tab":
		return m.subPage(-1), true
	case "f10", "shift+f10", "f16": // the menu key and shift+F10 (menu.go says what terminals send)
		return m.openRowMenu(), true
	}
	return nil, false
}

// subPageKey gives the key to the page other than the list; done is false on the list.
func (m *model) subPageKey(k tea.KeyMsg, s string) (cmd tea.Cmd, done bool) {
	switch m.tab {
	case tabProblems:
		switch s {
		case "esc":
			m.tab = tabList
			return m.requestDetail(), true
		}
		return m.needsKey(s), true
	case tabChanges:
		if s == "esc" && m.chg.of != "" {
			return m.openChangesOf("", ""), true // esc first shows every mod again
		}
		if s == "esc" {
			m.tab = tabList
			return m.requestDetail(), true
		}
		return m.changesKey(s), true
	case tabLibrary:
		return m.libraryKey(s), true
	case tabSearch:
		return m.fsKey(s), true
	case tabRules:
		return m.rulesKey(k), true
	case tabHome:
		return m.homeKey(s), true
	}
	return nil, false
}

// listKey: the keys of the list areas (16 §3.3). The arrows only navigate.
func (m *model) listKey(s string) tea.Cmd {
	if cmd, done := m.listMoveKey(s); done {
		return cmd
	}
	if cmd, done := m.listRowKey(s); done {
		return cmd
	}
	return m.listEditKey(s)
}

// listMoveKey handles the list keys that move the cursor, the area, the selection or
// the search; done is false for the others.
func (m *model) listMoveKey(s string) (cmd tea.Cmd, done bool) {
	c := m.col()
	switch s {
	case "up", "k", "ctrl+up":
		m.sel.anchor = ""
		return m.moveCursor(-1), true
	case "down", "j", "ctrl+down":
		m.sel.anchor = ""
		return m.moveCursor(1), true
	case "shift+up":
		return m.selExtend(-1), true
	case "shift+down":
		return m.selExtend(1), true
	case "home":
		return m.moveCursor(-len(c.view)), true
	case "end":
		return m.moveCursor(len(c.view)), true
	case "pgup":
		return m.moveCursor(-m.detailPage()), true // the list's cursor, a page (16 §3.3)
	case "pgdown":
		return m.moveCursor(m.detailPage()), true
	case "ctrl+a":
		return m.selectAll(), true
	case "left", "h":
		return m.areaStep(-1), true
	case "right", "l":
		return m.areaStep(1), true
	case "1", "2", "3", "4":
		return m.goArea(int(s[0] - '0')), true
	case "[":
		return m.goArea((int(m.focus)+2)%3 + 1), true
	case "]":
		return m.goArea((int(m.focus)+1)%3 + 1), true
	case "/", "ctrl+f":
		m.detailFocus = false
		if m.focus == cStaging {
			m.editing = true // Staging keeps its own search
			return nil, true
		}
		m.bar.typing = true
		return nil, true
	case `\`:
		return m.toggleBar(), true
	case "esc":
		// back one level (16 §3.1): the selection, then the search and the filters
		switch {
		case m.selCount() > 0:
			m.clearSel()
		case c.filter != "":
			c.filter = ""
			m.refilterCol(m.focus, c.curID())
		case m.bar.active():
			m.bar.search, m.bar.filters = "", nil
			return m.barChanged(), true
		}
		return nil, true
	case "ctrl+@", "ctrl+ ", "v":
		return m.selToggle(), true
	}
	return nil, false
}

// listRowKey handles the list keys that act on the cursor's row; done is false for the others.
func (m *model) listRowKey(s string) (cmd tea.Cmd, done bool) {
	c := m.col()
	switch s {
	case "x":
		if it := c.cur(); it != nil && it.id != "" {
			m.act(Tf("Switched the version of %s", it.name), "swap", it.ref)
		}
		return m.requestDetail(), true
	case "enter":
		if it := c.cur(); it != nil && it.id != "" {
			m.full, m.fullOff, m.fullSec = true, 0, 0
			return tea.Batch(m.requestDetail(), m.loadFullSecs()), true
		}
		return nil, true
	case "ctrl+o":
		if it := c.cur(); it != nil {
			return m.openFolderOf(it.id), true
		}
		return nil, true
	case "ctrl+w":
		if it := c.cur(); it != nil {
			return m.openWorkshopID(m.workshopOf(it.id)), true
		}
		return nil, true
	case "ctrl+s":
		if it := c.cur(); it != nil {
			return m.openWorkshopSteamID(m.workshopOf(it.id)), true
		}
		return nil, true
	case "C":
		if it := c.cur(); it != nil && it.id != "" {
			return m.openChangesOf(it.id, it.name), true
		}
		return nil, true
	case "r":
		// Load-order rules with the form for this mod (16 §2.5): the window's rules card
		it := c.cur()
		if it == nil || it.id == "" {
			m.say(sayInfo, T("Choose a mod in the lists first"))
			return nil, true
		}
		return m.openRules(it), true
	}
	return nil, false
}

// listEditKey handles the list keys that change the list or open its tools.
func (m *model) listEditKey(s string) tea.Cmd {
	switch s {
	case "g":
		return m.tagKey()
	case "n":
		return m.noteKey()
	case "delete":
		return m.delKey(m.editorOps(), m.runEditorOp)
	case "c":
		return m.openChangesOf("", "")
	case "e":
		return m.exportChoice()
	case "i":
		m.detailTech = !m.detailTech
		m.detailRef = ""
		return m.requestDetail()
	case " ":
		return m.space()
	case "t":
		return m.stageKey()
	case "T":
		return m.stageAllKey()
	case "K":
		return m.moveBy(-1)
	case "J":
		return m.moveBy(1)
	case "alt+K", "alt+k":
		return m.moveBy(-10)
	case "alt+J", "alt+j":
		return m.moveBy(10)
	case "<", ">", "=":
		m.resizeKey(s)
		return nil
	case "z":
		m.wrapKey()
		return nil
	case "S":
		return m.listAction(view.ListSort)
	case "w":
		return m.listAction(view.ListSave)
	case "A":
		return m.startAnalyze() // check the files again (16 §3.5)
	case "H":
		return m.chooseHistory()
	case "u", "ctrl+z":
		m.act(T("Undid the last change"), "undo")
		return m.requestDetail()
	case "ctrl+r", "ctrl+y":
		m.act(T("Redid the change"), "redo")
		return m.requestDetail()
	case "L":
		return m.goLaunch() // Start first, as in the window (16 §2.5)
	}
	return nil
}

// stageAllKey is T: in staging, everything back in place; elsewhere, every enabled mod
// into staging, as in the window (16 §3.5).
func (m *model) stageAllKey() tea.Cmd {
	if m.focus != cStaging {
		m.verb(view.StageAll(m.app))
		m.clearSel()
		return m.requestDetail()
	}
	n := len(m.cols[cStaging].items)
	if n == 0 {
		m.say(sayInfo, T("Staging is empty"))
		return nil
	}
	m.act(Tf("Put %s back in place", plural(n, "mod")), "stage", "restore", "--all")
	m.clearSel()
	return m.requestDetail()
}

// filterKey: typing the search of the focused list (16 §3.7). The status line counts the
// matches in the other lists; tab takes the search to the next list that has any.
func (m *model) filterKey(k tea.KeyMsg) tea.Cmd {
	c := m.col()
	keep := c.curID()
	switch k.Type {
	case tea.KeyEnter:
		m.editing = false
		return nil
	case tea.KeyEsc:
		m.editing, c.filter = false, ""
	case tea.KeyTab:
		// tab takes the grey completion when there is one (16 §3.7), else goes to the
		// next list with matches
		g := m.searchGhost()
		if g == "" {
			return m.searchJump()
		}
		c.filter += g
	case tea.KeyBackspace:
		if r := []rune(c.filter); len(r) > 0 {
			c.filter = string(r[:len(r)-1])
		}
	case tea.KeyRunes, tea.KeySpace:
		c.filter += string(k.Runes)
	case tea.KeyUp:
		return m.moveCursor(-1)
	case tea.KeyDown:
		return m.moveCursor(1)
	case tea.KeyPgUp:
		return m.scrollDetail(-m.detailPage())
	case tea.KeyPgDown:
		return m.scrollDetail(m.detailPage())
	default:
		return nil
	}
	m.refilterCol(m.focus, keep)
	return m.requestDetail()
}

// otherMatches counts what the focused list's search finds in each other list.
func (m *model) otherMatches() [3]int {
	var n [3]int
	q := m.col().filter
	match, fallback := m.matcher(q)
	if match == nil {
		return n
	}
	for k := range m.cols {
		if colKind(k) == m.focus {
			continue
		}
		for i := range m.cols[k].items {
			if match(&m.cols[k].items[i]) {
				n[k]++
			}
		}
		if n[k] == 0 && fallback != nil {
			for i := range m.cols[k].items {
				if fallback(&m.cols[k].items[i]) {
					n[k]++
				}
			}
		}
	}
	return n
}

// searchGhost is the completion of the focused list's search: a field name or a value
// (view.CompleteQuery), from the tags of every list.
func (m *model) searchGhost() string {
	var tags []string
	for k := range m.cols {
		for i := range m.cols[k].items {
			tags = append(tags, m.cols[k].items[i].tags...)
		}
	}
	return view.CompleteQuery(m.col().filter, tags)
}

// searchJump: tab while searching takes the search to the next list (to the right, round)
// with matches, on its first match, and ends the typing there.
func (m *model) searchJump() tea.Cmd {
	n := m.otherMatches()
	q := m.col().filter
	for d := 1; d < 3; d++ {
		k := colKind((int(m.focus) + d) % 3)
		if n[k] == 0 {
			continue
		}
		from := m.focus
		m.cols[from].filter = ""
		m.refilterCol(from, m.cols[from].curID())
		m.setFocus(k)
		m.editing = false
		if k != cStaging {
			m.bar.search = q // the other lists share the filter bar
			return m.barChanged()
		}
		c := m.col()
		c.filter, c.cursor = q, 0
		m.refilterCol(k, "")
		return m.requestDetail()
	}
	m.say(sayInfo, T("No other area has a match"))
	return nil
}

// searchLine: "other lists: Disabled 2 · Staging 0 · tab jumps to the next one with matches".
func (m *model) searchLine() string {
	if m.col().filter == "" {
		return ""
	}
	n := m.otherMatches()
	var parts []string
	for k := cInactive; k <= cStaging; k++ {
		if k != m.focus {
			parts = append(parts, fmt.Sprintf("%s %d", k.title(), n[k]))
		}
	}
	return T("Other areas: ") + strings.Join(parts, "  ") + "  " + T("tab jumps to the next area with matches")
}

func (m *model) promptKey(k tea.KeyMsg) tea.Cmd {
	p := m.prompt
	switch k.Type {
	case tea.KeyEnter:
		m.prompt = nil
		return p.submit(m, strings.TrimSpace(p.text))
	case tea.KeyEsc:
		m.prompt = nil
	case tea.KeyBackspace:
		if r := []rune(p.text); len(r) > 0 {
			p.text = string(r[:len(r)-1])
		}
	case tea.KeyRunes, tea.KeySpace:
		p.text += string(k.Runes)
	}
	return nil
}

func (m *model) panelKey(s string) tea.Cmd {
	p := m.panel
	page := max(m.h-bodyTop-4, 1)
	if p.choices != nil {
		if f := p.keys[s]; f != nil {
			return f(m) // the chooser's own keys (the Game Config picker's x)
		}
		switch s {
		case "up", "k":
			p.choice = max(0, p.choice-1)
		case "down", "j":
			p.choice = min(len(p.choices)-1, p.choice+1)
		case "enter":
			m.panel = nil
			if p.onPickAt != nil {
				return p.onPickAt(m, p.choice)
			}
			return p.onPick(m, p.choices[p.choice])
		case "d", "delete":
			if p.onDelete != nil {
				m.panel = nil
				return p.onDelete(m, p.choices[p.choice])
			}
		case "esc", "q":
			m.panel = nil
		}
		return nil
	}
	if f := p.keys[s]; f != nil {
		return f(m)
	}
	switch s {
	case ":":
		m.panel = nil // one command after another (16 §9.4)
		return m.openCmdLine()
	case "down", "j":
		p.off = min(p.off+1, max(len(m.panelText())-page, 0))
	case "up", "k":
		p.off = max(p.off-1, 0)
	case "pgdown", " ":
		p.off = min(p.off+page, max(len(m.panelText())-page, 0))
	case "pgup":
		p.off = max(p.off-page, 0)
	case "enter":
		m.panel = nil
		if p.onEnter != nil {
			return p.onEnter(m)
		}
	case "esc", "q":
		m.panel = nil
	}
	return nil
}

func (m *model) chooseEnv() tea.Cmd {
	envs := view.EnvironmentRows(m.app, "")
	if len(envs) == 0 {
		m.say(sayInfo, T("No game configs yet (archo env add)"))
		return nil
	}
	p := &panel{title: T("Switch game config"), nav: 8, navSub: view.PageEnv, choiceCurrent: map[int]bool{}, choiceHeads: map[int]string{}}
	labels := map[string]string{}
	// grouped by installation, in the order the installations first appear (as env list):
	// a heading with the game and its folder, then its Game Configs (16 §9.1)
	var games []string
	byGame := map[string][]view.EnvRow{}
	for _, e := range envs {
		if byGame[e.GameID] == nil {
			games = append(games, e.GameID)
		}
		byGame[e.GameID] = append(byGame[e.GameID], e)
	}
	for _, g := range games {
		rows := byGame[g]
		p.choiceHeads[len(p.choices)] = strings.TrimSpace(rows[0].Installation + "  " + rows[0].Path)
		for _, e := range rows {
			if e.Name == m.envName {
				p.choice = len(p.choices)
				p.choiceCurrent[p.choice] = true
			}
			p.choices = append(p.choices, e.Name)
			labels[e.Name] = e.Name
		}
	}
	// the shared-game-folder notice stays until x acknowledges it: opening the picker (or
	// the window's Game Config page drawing it) is not reading it
	if text := view.AliasNoticeText(m.app); text != "" {
		p.lines = []string{text, T("x: Don't show again")}
		p.keys = map[string]func(*model) tea.Cmd{"x": func(m *model) tea.Cmd {
			if err := m.app.AcknowledgeAliasNotice(); err != nil {
				m.say(sayFail, m.humanize(err.Error()))
				return nil
			}
			m.panel.lines, m.panel.keys = nil, nil
			return nil
		}}
	}
	p.choiceLabels = labels
	p.choices = append(p.choices, "+ add-environment")
	p.choiceLabels["+ add-environment"] = "+ " + T("Add game config")
	p.onPick = func(m *model, name string) tea.Cmd {
		if name == "+ add-environment" {
			cmd := m.openCmdLine()
			m.cmdl.info = T("Add a game config: archo env add <name> --game <folder> --saves own (or --like <config>)")
			return cmd
		}
		m.app.EnvName = ""
		if m.act(Tf("Switched to %s", name), "env", "use", name) {
			m.switched()
		}
		return m.requestDetail()
	}
	p.onDelete = func(m *model, name string) tea.Cmd {
		if name != "+ add-environment" {
			m.removeEnv(name)
		}
		return nil
	}
	m.panel = p
	return nil
}

// removeEnv shows the dry run of removing an environment; enter removes it (16 §2.14).
func (m *model) removeEnv(name string) {
	r, err := m.app.EnvRemovePreview(name)
	if err != nil {
		m.say(sayFail, m.humanize(err.Error()))
		return
	}
	lines := append(view.EnvRemovalLines(r), "", Tf("enter: %s · esc: cancel", T("Remove game config")))
	m.panel = &panel{title: view.EnvRemovalTitle(r), lines: lines,
		onEnter: func(m *model) tea.Cmd {
			m.app.EnvName = ""
			if m.act(Tf("Removed game config %s", name), "env", "remove", name, "--yes") {
				for k := range m.cols {
					m.cols[k].cursor, m.cols[k].off, m.cols[k].filter = 0, 0, ""
					m.refilterCol(colKind(k), "")
				}
				m.detailRef = ""
				m.prob.loaded = false
			}
			return m.requestDetail()
		}}
}

// ---- mouse (16 §3.3, §8.5) ----

// hit returns the column slot and view index under a point (index -1: the title row or
// below the last row; ok false: not over a list column).
func (m *model) hit(x, y int) (colKind, int, bool) {
	l := m.layout()
	for _, s := range l.slots {
		if x < s.x || x >= s.x+s.w {
			continue
		}
		rm := m.rowMap[s.kind]
		y := y - bodyTop - m.barLines()
		if y < 0 || y >= len(rm) {
			return s.kind, -1, true
		}
		return s.kind, rm[y], true
	}
	return 0, -1, false
}

func (m *model) mouse(e tea.MouseMsg) tea.Cmd {
	if m.cmdOn {
		return nil // the command line takes keys only
	}
	if m.loadErr != nil && m.panel == nil && m.menu == nil {
		return nil // no Game Config: nothing on the screen to click (noGameKey)
	}
	wheel := 0
	switch e.Button {
	case tea.MouseButtonWheelDown:
		wheel = 3
	case tea.MouseButtonWheelUp:
		wheel = -3
	}
	if m.menu != nil {
		if e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft {
			return m.menuClick(e.X, e.Y)
		}
		if e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonRight {
			m.menu = nil
		}
		return nil
	}
	// the navigation and context rows: a click opens the page or sub-page (16 §9.1)
	if e.Y < bodyTop-1 && e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft && m.prompt == nil && m.pal == nil && m.tags == nil && m.pos == nil {
		return m.navClick(e.X, e.Y)
	}
	if m.tab == tabLibrary && e.Action == tea.MouseActionPress && m.panel == nil && m.prompt == nil && m.pal == nil && m.tags == nil && m.pos == nil && !m.libr.full {
		switch e.Button {
		case tea.MouseButtonRight:
			return m.libRightClick(e.X, e.Y)
		case tea.MouseButtonLeft:
			return m.libClick(e)
		}
	}
	if m.prompt != nil || m.editing || m.panel != nil || m.insp != nil || m.tab != tabList || m.full || m.pal != nil || m.tags != nil || m.pos != nil {
		return m.wheelKeys(wheel)
	}
	return m.listMouse(e, wheel)
}

// wheelKeys turns the wheel into arrow keys for what is open over the list.
func (m *model) wheelKeys(wheel int) tea.Cmd {
	var cmds []tea.Cmd
	for i := 0; i < 3 && wheel != 0; i++ { // the wheel scrolls three lines
		if wheel > 0 {
			cmds = append(cmds, m.key(tea.KeyMsg{Type: tea.KeyDown}))
		} else {
			cmds = append(cmds, m.key(tea.KeyMsg{Type: tea.KeyUp}))
		}
	}
	return tea.Batch(cmds...)
}

// listMouse handles the mouse on the list page: the wheel, the detail column, column
// widths, a row's menu and clicks on rows.
func (m *model) listMouse(e tea.MouseMsg, wheel int) tea.Cmd {
	// The wheel scrolls the detail wherever the pointer is; the focus stays (16 §3.3).
	if wheel != 0 {
		return m.scrollDetail(wheel)
	}
	// A click on the detail column focuses it (area 4).
	if l := m.layout(); l.detailW > 0 && e.X >= l.detailX && e.Y >= bodyTop {
		if e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft {
			m.detailFocus = true
		}
		return nil
	}
	// Dragging the gap after a list column sets its width (16 §2.5).
	if r := m.resizing; r != nil {
		switch e.Action {
		case tea.MouseActionMotion:
			m.setColW(r.kind, r.w0+e.X-r.x0)
		case tea.MouseActionRelease:
			m.setColW(r.kind, r.w0+e.X-r.x0)
			m.resizing = nil
			m.saveColPrefs()
		}
		return nil
	}
	if e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonLeft && e.Y >= bodyTop {
		if k, w, ok := m.gapAt(e.X); ok {
			m.resizing = &resizeDrag{kind: k, x0: e.X, w0: w}
			return nil
		}
	}
	k, i, ok := m.hit(e.X, e.Y)
	if e.Action == tea.MouseActionPress && e.Button == tea.MouseButtonRight && ok && i >= 0 {
		// a right click: the row's menu at the pointer (16 §8.5); a selected row keeps the selection
		c := &m.cols[k]
		if k != m.focus || !m.marked[c.items[c.view[i]].id] {
			m.setFocus(k)
			m.clearSel()
		}
		c.cursor = i
		return m.openMenu(m.editorOps(), e.X+1, e.Y+1, func(m *model, code string) tea.Cmd { return m.runEditorOp(code) })
	}
	if e.Action != tea.MouseActionPress || e.Button != tea.MouseButtonLeft || !ok {
		return nil
	}
	return m.listClick(e, k, i)
}

// listClick is a left click on row i of list k. Click: the cursor; shift+click: a range
// from the cursor; ctrl+click: add or remove one row. Another list drops the selection
// (16 §3.4). Moving is done with verbs.
func (m *model) listClick(e tea.MouseMsg, k colKind, i int) tea.Cmd {
	m.setFocus(k)
	c := &m.cols[k]
	if i < 0 {
		return m.requestDetail()
	}
	switch {
	case e.Ctrl:
		c.cursor = i
		m.selToggle()
	case e.Shift:
		if m.sel.anchor == "" {
			m.sel.anchor, m.sel.base = c.curID(), map[string]bool{}
			for id := range m.marked {
				m.sel.base[id] = true
			}
		}
		c.cursor = i
		m.selRangeTo()
	default:
		c.cursor = i
		m.sel.anchor = ""
	}
	return m.requestDetail()
}

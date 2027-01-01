package tui

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Loading Can it run (16 §5; the items and the screen are in needs.go), the analysis in a child
// process (A) and the choice of log (l).

type probState struct {
	seq           int
	reading       bool
	readKey       string
	logPending    bool // a log is left out of the items until it is read (refsDoneMsg)
	logKey        string
	memoryReading bool
	memoryAt      time.Time
	items         []need
	cursor, off   int
	stale         bool
	never         bool
	loaded        bool
	countsKey     string
	// countsReading is the change key a reload off the screen goroutine is reading for
	// (problemCounts); "" none.
	countsReading string
	// status is each mod's row icon and need the top bar's number: the counted items of
	// Can it run (16 §7, §4.2, §7).
	status map[string]int
	need   int
	open   map[string]bool // folded items shown open (enter), by text
	base   []view.Need     // the analysis' items; the running game's lead them (16 §2.1)
	// lastRun says which run the last-run section is from ("the list · Sep 29 19:41")
	lastRun    string
	missingLog string
	rail       *view.Rail // Mod updates and the security scan's coverage (16 §2.4)
	// lastSave is the last-save status line (view.Needs.LastSave); nil none.
	lastSave *view.LastSaveView
	// The other status lines (16 §2.4): the memory estimate, and the last run in short
	// (the game log lists its errors). failed: the file check did not finish.
	memory *app.MemoryAssessment
	run    *view.RunSummary
	failed bool
	// more: the two uncounted groups are shown (m); restErrors and restHints count them.
	more                  bool
	restErrors, restHints int
	// elsewhere is what this page leaves to another page (view.Needs.Elsewhere, 16 §2.4)
	elsewhere []view.Elsewhere
}

// analysis progress plumbing
type analyzeLineMsg struct {
	line string
	ch   <-chan string
}
type analyzeDoneMsg struct{ err error }

// refsDoneMsg: the log's reference index after a check is built, or its build ended without.
type refsDoneMsg struct{}

// AnalyzeRunner runs the Def/Patch analysis for an environment; nil in Options means the
// `archo analyze` child process.
type AnalyzeRunner func(envName string, progress func(string)) error

func (m *model) ensureProblems() tea.Cmd {
	// The player looks at problems now: include the newest log, parsing it if needed.
	m.app.LazyLog, m.app.LogCacheOnly = false, false
	m.prob.seq++
	m.prob.reading = true
	seq, scope, key := m.prob.seq, m.pageScope(), m.pageKey()
	readKey, logKey := m.prob.readKey, m.prob.logKey
	// Parsing the log can itself write a report. Local edits change the scope;
	// a worker's own report must not invalidate its answer.
	valid := func(m *model) bool {
		if m.tab != tabProblems || m.prob.seq != seq || m.pageScope() != scope {
			return false
		}
		m.prob.reading = false
		return true
	}
	return m.bgWhen(valid, func(a *app.App) func(*model) tea.Cmd {
		st, err := a.Loadout()
		logPath, stamp := "", ""
		if err == nil && st != nil {
			logPath = a.ProblemLog(st)
			stamp = logPath
			if fi, e := os.Stat(logPath); e == nil {
				stamp = fmt.Sprintf("%s|%d|%d", logPath, fi.Size(), fi.ModTime().UnixNano())
			}
		}
		if err == nil && readKey == key && logKey == stamp {
			return func(m *model) tea.Cmd { return m.checkProblems() }
		}
		var vn *view.Needs
		if err == nil {
			defer readsLog(a)()
			ps, e := a.Problems(false, nil)
			err = e
			if err == nil {
				vn = view.BuildNeeds(a, st, ps)
			}
		}
		return func(m *model) tea.Cmd {
			if err != nil {
				m.say(sayFail, m.humanize(err.Error()))
				return nil
			}
			m.setNeeds(vn)
			m.prob.readKey, m.prob.logKey = key, stamp
			if m.newLog && m.st != nil {
				if cur, _ := m.app.LogPaths(m.st); cur != "" && logPath == cur {
					m.app.SelectLog(m.st, cur)
					m.newLog = false
				}
			}
			return m.checkProblems()
		}
	})
}

func (m *model) checkProblems() tea.Cmd {
	if (m.prob.stale || m.prob.never) && !m.analyzing {
		before := m.status
		cmd := m.startAnalyzeOf(true)
		m.analyzeQuiet, m.status = true, before
		return tea.Batch(cmd, m.startMemoryEstimate(false))
	}
	return m.startMemoryEstimate(false)
}

// loadProblems reads the problems (declaration layer now, Def/Patch layers as stored) and
// builds the items of Can it run from them (16 §5).
func (m *model) loadProblems() {
	defer readsLog(m.app)()
	key := m.app.Store.ChangeKey()
	ps, err := m.app.Problems(false, nil)
	var vn *view.Needs
	if err == nil {
		vn = view.BuildNeeds(m.app, m.st, ps)
	}
	m.problemsRead(key, vn, err)
}

// problemsRead holds the items read at change key key, or the failure.
func (m *model) problemsRead(key string, vn *view.Needs, err error) {
	p := &m.prob
	p.loaded = true
	p.countsKey = key
	if err != nil {
		p.base, p.items, p.need, p.status, p.lastRun, p.elsewhere = nil, nil, 0, map[string]int{}, "", nil
		p.missingLog = ""
		m.say(sayFail, err.Error())
		return
	}
	// The newest log was parsed into this list (06 §4): it has been seen.
	if m.newLog && m.st != nil {
		if cur, _ := m.app.LogPaths(m.st); cur != "" && !m.app.LazyLog && m.app.ProblemLog(m.st) == cur {
			m.app.SelectLog(m.st, cur)
			m.newLog = false
		}
	}
	m.setNeeds(vn)
	p.countsKey = key
	// The initial cache-only read is complete when there is no log. Opening the
	// page still checks its log path/mtime on the worker before reusing these items.
	p.readKey, p.logKey = m.pageKey(), ""
}

func (m *model) setNeeds(vn *view.Needs) {
	p := &m.prob
	p.loaded, p.countsKey = true, m.app.Store.ChangeKey()
	p.never, p.stale, p.logPending = vn.Never, vn.Stale, vn.LogPending
	p.base, p.status, p.need, p.lastRun, p.elsewhere = vn.Items, vn.Status, vn.Count, vn.LastRun, vn.Elsewhere
	p.missingLog = vn.MissingLog
	p.lastSave = vn.LastSave
	p.memory, p.run, p.failed = vn.Memory, vn.Run, vn.Error != ""
	p.rail = view.BuildRail(m.app, m.st)
	m.composeNeeds()
}

// composeNeeds lists what the screen's cursor moves over (16 §2.4): the two counted groups,
// and the two uncounted ones when they are shown. The run's errors (the last run's and the
// running game's) are status lines and the game log's, and memory that fits is a status
// line too.
func (m *model) composeNeeds() {
	p := &m.prob
	p.restErrors, p.restHints = 0, 0
	var items []view.Need
	for _, it := range p.base {
		switch {
		case it.Into != "" || it.Section >= view.SectionRun:
		case it.Kind == "memory.capacity" && it.Section != view.SectionStart:
		case it.Section == view.SectionErrors:
			p.restErrors++
			if p.more {
				items = append(items, it)
			}
		case it.Section == view.SectionHint:
			p.restHints++
			if p.more {
				items = append(items, it)
			}
		default:
			items = append(items, it)
		}
	}
	p.items = m.toNeeds(items)
	p.cursor = min(p.cursor, max(len(p.items)-1, 0))
}

// needCount is the top bar's "Can it run N" number (16 §2.2): problems, identity
// questions, an external change of the list, a list saved for another game version, and
// the running game's errors. The last run's errors, which the screen still lists, are not
// in it: they are the game log's (16 §2.4).
// It reads nothing: update keeps the items current (problemCounts).
func (m *model) needCount() int {
	n := m.prob.need
	if m.live != nil {
		for _, it := range m.live.Items {
			if it.Counted {
				n++
			}
		}
	}
	return n
}

// problemCounts reloads the items when the database changed (an edit, a rule, an answer).
// The first read is in place, for the first frame; later ones run off the screen goroutine,
// so an edit key draws its frame before Can it run's number catches up (16 §10). A read
// that a newer change overtook is dropped, and the next update reads again.
func (m *model) problemCounts() tea.Cmd {
	if m.loadErr != nil {
		return nil
	}
	if !m.prob.loaded {
		m.loadProblems()
		return nil
	}
	key := m.app.Store.ChangeKey()
	if m.prob.countsKey == key || m.prob.countsReading == key {
		return nil
	}
	m.prob.countsReading = key
	return m.bg(func(a *app.App) func(*model) tea.Cmd {
		st, err := a.Loadout()
		var vn *view.Needs
		if err == nil {
			defer readsLog(a)()
			ps, e := a.Problems(false, nil)
			if err = e; err == nil {
				vn = view.BuildNeeds(a, st, ps)
			}
		}
		return func(m *model) tea.Cmd {
			if m.prob.countsReading == key {
				m.prob.countsReading = ""
			}
			if m.loadErr != nil || m.app.Store.ChangeKey() != key {
				return nil
			}
			m.problemsRead(key, vn, err)
			return nil
		}
	})
}

func (m *model) startAnalyze() tea.Cmd { return m.startAnalyzeOf(false) }

// startAnalyzeOf starts the analysis child; background marks the check that opening the
// problems view starts by itself (low priority, a few threads: app.SetAnalyzeBackground).
func (m *model) startAnalyzeOf(background bool) tea.Cmd {
	if m.analyzing || m.loadErr != nil {
		return nil
	}
	m.analyzing, m.analyzeQuiet = true, false
	m.app.Refs.Stop() // the check reads the same files
	clock := app.NewCheckClock()
	m.analyzeClock = clock
	m.status = T("Analyzing…")
	run, name := m.opts.Analyze, m.envName
	if run == nil {
		home, pace := m.app.Home, m.app.Pace
		run = func(env string, progress func(string)) error {
			return app.ChildAnalyzeClocked("", home, env, "", "", background, clock, pace, progress)
		}
	}
	ch := make(chan string, 16)
	done := make(chan error, 1)
	go func() {
		done <- run(name, func(s string) {
			select {
			case ch <- s:
			default: // drop progress lines rather than block the analysis
			}
		})
		close(ch)
	}()
	wait := func() tea.Msg {
		if l, ok := <-ch; ok {
			return analyzeLineMsg{line: l, ch: ch}
		}
		return analyzeDoneMsg{err: <-done}
	}
	m.analyzeWait = wait
	return wait
}

// startRefs has the log's reference index built after a check (app.RefBuilds), which no
// longer waits for it. Until it ends, a log that needs it is left out of the problems
// (app.NoRefIndexWait); then they are read again.
func (m *model) startRefs() tea.Cmd {
	ended := make(chan struct{})
	from := m.app.AnalyzeFrom(m.envName)
	m.app.Refs.Start(from, "", func() { close(ended) })
	if !m.app.Refs.Busy() {
		return nil
	}
	return func() tea.Msg { <-ended; return refsDoneMsg{} }
}

// readsLog is called before a read that may need the log's reference index, and what it
// returns after it: no screen waits for a build that runs (app.NoRefIndexWait; refsDoneMsg
// reads again after it); without one the read builds the index itself.
func readsLog(a *app.App) func() {
	old := a.RefIndexWait
	a.RefIndexWait = 0
	if a.Refs.Busy() {
		a.RefIndexWait = app.NoRefIndexWait
	}
	return func() { a.RefIndexWait = old }
}

func (m *model) analyzeMsg(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case refsDoneMsg:
		if m.prob.logPending && !m.analyzing && !m.app.Refs.Busy() {
			m.prob.countsKey, m.prob.readKey = "", ""
			return m.problemCounts()
		}
	case analyzeLineMsg:
		if !m.analyzeQuiet {
			m.status = T("Analyzing…") + " " + strings.TrimPrefix(msg.line, "progress: ")
		}
		return m.analyzeWait
	case analyzeDoneMsg:
		m.analyzing = false
		m.analyzeClock.Lap("ui") // until the terminal took the result
		var refs tea.Cmd
		if msg.err == nil {
			refs = m.startRefs()
		}
		if msg.err != nil {
			m.openPanel(T("Analysis failed"), view.ErrorText(msg.err.Error()))
		} else if !m.analyzeQuiet {
			m.status = T("Analysis done")
		}
		m.reload()
		m.analyzeClock.Lap("reload")
		m.loadProblems()
		m.analyzeClock.Lap("findings")
		if msg.err == nil {
			m.offerSlowCheck()
		}
		return refs
	}
	return nil
}

// offerSlowCheck opens the slow-check prompt (16 §2.14 "Slow checks") after a check that
// took longer than view.SlowCheckAfter: the question, exactly what would be sent, and its
// keys. It never replaces a panel the player has open.
func (m *model) offerSlowCheck() {
	if m.panel != nil || m.analyzeClock == nil {
		return
	}
	p := view.SlowCheckOf(m.app, m.analyzeClock, time.Since(m.analyzeClock.Began))
	if p == nil {
		return
	}
	body := p.Preview
	m.openPanel(T("Slow check"), p.Text+"\n\n"+body+"\n\n"+T("enter: send · a: always send · esc: not now"))
	m.panel.wrap = true // the sentence and the keys; the body stays exact
	m.panel.exact = strings.Count(p.Text, "\n") + 2
	m.panel.exactEnd = m.panel.exact + strings.Count(body, "\n") + 1
	a := m.app
	send := func(always bool) func(*model) tea.Cmd {
		return func(m *model) tea.Cmd {
			m.panel = nil
			if always {
				if err := view.AlwaysSendSlowChecks(a); err != nil {
					m.say(sayFail, err.Error())
					return nil
				}
			}
			return func() tea.Msg {
				err := view.SendSlowCheck(a, body)
				return bgMsg{apply: func(m *model) tea.Cmd {
					if err != nil {
						m.say(sayFail, T("Couldn't send the timings"))
					} else {
						m.say(sayOK, T("Sent. Thank you."))
					}
					return nil
				}}
			}
		}
	}
	m.panel.onEnter = send(false)
	m.panel.keys = map[string]func(*model) tea.Cmd{"a": send(true)}
}

// chooseLog picks Player.log or Player-prev.log; its clusters join the Problems view as
// log.* problems (16 §2, §7.3).
func (m *model) chooseLog() tea.Cmd {
	if m.st == nil {
		return nil
	}
	cur, prev := m.app.LogPaths(m.st)
	if cur == "" {
		cur, prev = prev, ""
	}
	if cur == "" {
		m.status = T("No Player.log found")
		return nil
	}
	p := &panel{title: T("Choose a log to analyze (enter)"), choices: []string{cur}, nav: 3}
	if prev != "" {
		p.choices = append(p.choices, prev)
	}
	p.onPick = func(m *model, path string) tea.Cmd {
		if err := m.app.SelectLog(m.st, path); err != nil {
			m.openPanel(T("error: "), view.ErrorText(err.Error()))
			return nil
		}
		m.newLog = false
		m.tab = tabProblems
		m.prob.cursor, m.prob.off = 0, 0
		m.loadProblems()
		m.say(sayOK, T("Log read"))
		return m.ensureProblems()
	}
	m.panel = p
	return nil
}

package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §9.1: while the game runs the status line says so and its errors lead their section; when it
// exits both go.
func TestLiveGame(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	running := true
	e.App.GameProbe = func(string) *app.GameRun {
		if !running {
			return nil
		}
		return &app.GameRun{PID: 42, Started: e.Now().Add(-10 * time.Minute)}
	}
	m := direct(t, e, 160, 40)
	m.Update(liveTick{})
	if m.live == nil || !m.live.Running || m.live.Errors == 0 {
		t.Fatalf("live: %+v", m.live)
	}
	// the status line says so, the errors an amber number beside it; the top bar does not
	line := ansi.Strip(m.statusLine())
	if want := ic.unsaved + " " + view.LiveText(m.live) + " " + itoa(m.live.Errors); !strings.HasSuffix(strings.TrimRight(line, " "), want) {
		t.Fatalf("status line %q, want %q at its end", line, want)
	}
	if bar := ansi.Strip(m.topBar()); strings.Contains(bar, view.LiveText(m.live)) || strings.Contains(bar, "RimArcho  RimArcho") {
		t.Fatalf("top bar %q", bar)
	}
	// a message takes the left of the line; the game stays on the right
	m.say(sayOK, "done")
	if line := ansi.Strip(m.statusLine()); !strings.HasPrefix(line, "✓ done") || !strings.Contains(line, view.LiveText(m.live)) {
		t.Fatalf("status line with a message %q", line)
	}
	// Can it run: this run is a status line, not items (16 §2.4), and the top bar counts it
	for _, it := range m.prob.items {
		if it.section >= view.SectionRun {
			t.Fatalf("a run's error is an item: %+v", it)
		}
	}
	m.tab = tabProblems
	if s := ansi.Strip(m.View()); !strings.Contains(s, "in this run") || !strings.Contains(s, T("Game running")) {
		t.Fatalf("no this-run line:\n%s", s)
	}
	if m.needCount() <= m.prob.need {
		t.Fatalf("the top bar %d does not count this run (the list alone %d)", m.needCount(), m.prob.need)
	}
	m.tab = tabList
	owner := view.LiveText(m.live)
	running = false
	m.Update(liveTick{})
	if line := ansi.Strip(m.statusLine()); strings.Contains(line, owner) {
		t.Fatalf("still running: %q", line)
	}
	if l := ansi.Strip(m.runLine()); strings.Contains(l, "in this run") || m.needCount() != m.prob.need {
		t.Fatalf("this run after exit: %q, top bar %d", l, m.needCount())
	}
}

// 16 §2.5: empty staging shows the history; enter on a step or version goes there
// immediately, and u restores the previous list.
func TestHistoryArea(t *testing.T) {
	e, _ := fixture(t)
	// On the fresh fixture the list is the saved version: going there changes nothing.
	t.Run("identical checkout is a no-op", func(t *testing.T) {
		m := direct(t, e, 160, 40)
		before := *m.st.WS
		depth := e.App.Store.StepCount(m.st.Plan.ID, "undo")
		for i, h := range m.hist {
			if h.Kind == "version" {
				m.histCur = i
				break
			}
		}
		if m.hist[m.histCur].Kind != "version" {
			t.Fatal("no saved version")
		}
		if strings.Contains(m.histLabel(), T("u undoes")) {
			t.Fatal("unconditional undo hint")
		}
		m.histGo()
		if m.status != T("No changes") {
			t.Fatalf("no-op feedback: %s", m.status)
		}
		after, err := e.App.Store.Workspace(m.st.Plan.ID)
		if err != nil {
			t.Fatal(err)
		}
		if *after != before || e.App.Store.StepCount(m.st.Plan.ID, "undo") != depth {
			t.Fatal("identical checkout mutated workspace/history")
		}
	})
	m := direct(t, e, 160, 40)
	e.MustRun("disable", "pkg:tester.a")
	m.reload()
	press(m, "3")
	s := ansi.Strip(m.View())
	step := Tf("Disabled %s", "Alpha")
	for _, want := range []string{T("History"), Tf("Now  %d unsaved", 1), step} {
		if !strings.Contains(s, want) {
			t.Fatalf("no %q in the history area:\n%s", want, s)
		}
	}
	if m.hist[m.histCur].Kind != "now" {
		t.Fatalf("cursor not on now: %+v", m.hist)
	}
	press(m, "down")
	if h := m.hist[m.histCur]; h.Kind != "undo" || h.Text != step {
		t.Fatalf("under now: %+v", h)
	}
	press(m, "enter")
	if got := activeNames(t, e); !strings.Contains(got, "Alpha") {
		t.Fatalf("Alpha not back: %s", got)
	}
	if m.hist[0].Kind != "redo" || m.hist[0].Text != step {
		t.Fatalf("no redo row: %+v", m.hist)
	}
	if s := ansi.Strip(m.View()); !strings.Contains(s, step) {
		t.Fatalf("redo row not drawn:\n%s", s)
	}
	// Make the current list differ from the saved version, so checkout must do work.
	e.MustRun("disable", "pkg:tester.a")
	m.reload()
	before := m.st.List.Encode()
	steps := e.App.Store.StepCount(m.st.Plan.ID, "undo")
	// A saved version: one enter loads it (one step, u brings the list back; 16 §6).
	press(m, "end")
	h := m.hist[m.histCur]
	if h.Kind != "version" {
		t.Fatalf("no version at the end: %+v", m.hist)
	}
	SetLang("zh")
	t.Cleanup(func() { SetLang("en") })
	press(m, "enter")
	if want := Tf("Back at v%d (unsaved)", h.Version) + Tf(", %s", T("u undoes")); m.armed != nil || m.status != want {
		t.Fatalf("status %q, want %q", m.status, want)
	}
	if got := activeNames(t, e); got != "Core, Alpha, Harmony" {
		t.Fatalf("one enter did not load the version: %s", got)
	}
	history, err := e.App.History()
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Undo) != steps+1 || history.Undo[0].Op != "checkout" {
		t.Fatalf("checkout is not one history step: %+v", history.Undo)
	}
	if line := ansi.Strip(m.statusLine()); !strings.Contains(line, "u 可撤销") {
		t.Fatalf("checkout status: %q", line)
	}
	SetLang("en")
	press(m, "u")
	if got := m.st.List.Encode(); got != before {
		t.Fatalf("u did not restore the previous list: %s, want %s", got, before)
	}
	if got := e.App.Store.StepCount(m.st.Plan.ID, "undo"); got != steps {
		t.Fatalf("undo stack after u: %d, want %d", got, steps)
	}
	// Staged mods take the place back from the history.
	press(m, "1")
	press(m, "t")
	if m.historyShown() {
		t.Fatal("history shown with mods in staging")
	}
}

// 09 §1: while another environment's game runs, the context row shows why launching is off
// instead of the L key.
func TestTopBarLaunchBlocked(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	m := direct(t, e, 160, 40)
	if bar := ansi.Strip(m.contextRow()); !strings.Contains(bar, "L "+T("Launch")) {
		t.Fatalf("no launch key: %q", bar)
	}
	m.live = &view.Live{Blocked: Tf("A game is already running (%s)", "second")}
	bar := ansi.Strip(m.contextRow())
	if !strings.Contains(bar, Tf("A game is already running (%s)", "second")) || strings.Contains(bar, "L "+T("Launch")) {
		t.Fatalf("blocked top bar: %q", bar)
	}
}

// G17 in the TUI: with no game running the status line says nothing about it, unless a new
// Player.log waits to be analysed; then it says so and which key opens Can it run.
func TestStatusLineAfterGame(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false) // a game ran, so there is one (with none, @ does nothing: noGameKey)
	m := direct(t, e, 160, 40)
	m.live = &view.Live{}
	if live, _ := m.liveStatus(); live != "" {
		t.Fatalf("idle status line %q", ansi.Strip(m.statusLine()))
	}
	m.live = &view.Live{NewLog: T("Analyse this run's log")}
	if line := strings.TrimSpace(ansi.Strip(m.statusLine())); !strings.HasSuffix(line, ic.unsaved+" "+T("Analyse this run's log")+"  shift+2") {
		t.Fatalf("new-log status line %q", line)
	}
	press(m, "@")
	if m.tab != tabProblems {
		t.Fatalf("shift+2 went to %d", m.tab)
	}
}

// The navigation row's digits are the entries' own shift keys: texture optimisation (shift+7)
// is under Mod library, so Game Config is 8 and clicking it opens the switcher, not textures
// (VM 2026-11-23: "7 Game Config" opened texture optimisation).
func TestTopBarDigitsAreShiftKeys(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	m := direct(t, e, 200, 40)
	bar := ansi.Strip(m.topBar())
	if !strings.Contains(bar, "8 "+T("Game config")) || strings.Contains(bar, "7 "+T("Game config")) {
		t.Fatalf("top bar %q", bar)
	}
	var pages []int
	for _, h := range m.nav.hits {
		pages = append(pages, h.page)
	}
	if len(pages) == 0 || pages[len(pages)-1] != 8 {
		t.Fatalf("hits %v", pages)
	}
}

// TestRule16TUIFollowsOutsideScan: 16 §9.1, 04 §1.6: a scan another process ended (the window,
// `archo scan`) reaches the open TUI at its next look, on the row the player is on (Linux
// round 13, finding 12: "not installed" until a restart).
func TestRule16TUIFollowsOutsideScan(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	m := direct(t, e, 160, 40)
	c := &m.cols[cInactive]
	n, at := len(c.items), c.curID()
	e.WriteMod(filepath.Join(e.Game, "Mods", "AAA New"), testkit.Sample("aaa.new", "AAA New"))
	e.MustRun("scan")
	m.Update(liveTick{})
	if len(c.items) != n+1 || at != "" && c.curID() != at {
		t.Fatalf("%d rows on %q after an outside scan, want %d on %q", len(c.items), c.curID(), n+1, at)
	}
	if seq := m.boardSeq; m.followOutsideScan() || m.boardSeq != seq {
		t.Fatal("read again without a new scan")
	}
}

// TestRule14TUIOpensDuringTestRun: 14 §1 "Busy": the TUI opens on the stored lists while a test
// run in another process holds the launch lock, not on "No game config" (round 13, finding 9).
func TestRule14TUIOpensDuringTestRun(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("status")
	lock, err := app.LockWorkspace(e.App.Home, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	if m := direct(t, e, 120, 30); m.loadErr != nil || m.st == nil {
		t.Fatalf("the TUI while the lock is held: %v", m.loadErr)
	}
}

// A search or filter without a match says so in every column, never "All mods are enabled"
// (round 13, finding 13).
func TestNoMatchIsNotAnEmptyList(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	m := direct(t, e, 200, 40)
	m.bar.search = "zzz-no-such-mod"
	finishPage(m, m.barChanged())
	s := ansi.Strip(m.View())
	if strings.Contains(s, T("All mods are enabled")) || !strings.Contains(s, "Nothing matches") {
		t.Fatalf("a search without a match:\n%s", s)
	}
}

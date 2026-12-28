package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule169TUIFollowsOutsidePlanUse: `archo plan use` in another terminal switches the
// open TUI's list page to the new current list at its next poll, as `archo env use` does;
// a list the player opened in the TUI stays open (16 §9.1, 07 §1.3; VM V2 2026-12-15: Start
// showed the new list, the list page kept the old one).
func TestRule169TUIFollowsOutsidePlanUse(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	e.MustRun("plan", "new", "r2")
	e.MustRun("plan", "new", "r3")
	e.MustRun("plan", "use", "default")
	m := direct(t, e, 160, 40)
	if m.st.Plan == nil || m.st.Plan.Name != "default" {
		t.Fatalf("start on %v", m.st.Plan)
	}
	m.Update(liveTick{}) // nothing moved: no reload
	seq := m.boardSeq
	m.Update(liveTick{})
	if m.boardSeq != seq {
		t.Fatal("a poll with nothing moved read the board again")
	}
	use(t, e, m, "r2") // another terminal
	poll(m)
	if m.st.Plan == nil || m.st.Plan.Name != "r2" {
		t.Fatalf("list page kept %v after an outside plan use", m.st.Plan)
	}
	launchMark(t, m, "r2")
	// a list opened in the TUI stays: the outside switch only moves what launches
	runCmd(m, m.openPlan(planID(t, e, "r3")))
	use(t, e, m, "default")
	poll(m)
	if m.st.Plan == nil || m.st.Plan.Name != "r3" {
		t.Fatalf("the opened list r3 left for %v", m.st.Plan)
	}
	if m.launches != "default" {
		t.Fatalf("the top bar says %q launches", m.launches)
	}
	launchMark(t, m, "default")
}

// A list opened that is not among the lists' tabs (the current one and those enabled last) takes
// their last place, so the page says which list it shows (VM round 13).
func TestOpenListHasATab(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	names := []string{"r2", "r3", "r4", "r5", "r6", "r7"}
	for _, n := range names {
		e.MustRun("plan", "new", n)
	}
	e.MustRun("plan", "use", "default")
	m := direct(t, e, 160, 40)
	runCmd(m, m.navRefresh())
	for _, n := range names {
		runCmd(m, m.openPlan(planID(t, e, n)))
		row := ansi.Strip(m.contextRow())
		if !strings.Contains(row, " "+n+" ") || !strings.Contains(row, " default "+ic.play) {
			t.Fatalf("%s is open: %q", n, row)
		}
	}
}

// poll is one live tick with its background read (the lists' tabs), without the next timer.
func poll(m *model) {
	_, cmd := m.Update(liveTick{})
	msg, _ := within(cmd)
	b, _ := msg.(tea.BatchMsg)
	for _, c := range b {
		if msg, ok := within(c); ok {
			if bg, ok := msg.(bgMsg); ok {
				bg.apply(m)
			}
		}
	}
}

// launchMark: ► stands at the list that launches after the poll, with no key pressed
// (pre-release VM round 2026-12-23: it stayed at the list from before).
func launchMark(t *testing.T, m *model, name string) {
	t.Helper()
	if row := ansi.Strip(m.contextRow()); !strings.Contains(row, " "+name+" "+ic.play) || strings.Count(row, ic.play) != 1 {
		t.Fatalf("► is not at %s: %q", name, row)
	}
}

// within runs a command to its end. The next poll's timer ends too, after livePoll, with a
// message poll ignores: giving up sooner took a read that was slow beside other tests for it.
func within(c tea.Cmd) (tea.Msg, bool) {
	if c == nil {
		return nil, false
	}
	out := make(chan tea.Msg, 1)
	go func() { out <- c() }()
	select {
	case msg := <-out:
		return msg, true
	case <-time.After(time.Minute):
		return nil, false
	}
}

// use makes a list current as another process does: in the database only (MustRun would
// run on the TUI's own App).
func use(t *testing.T, e *testkit.Env, m *model, name string) {
	t.Helper()
	if err := e.App.Store.SetCurrentPlan(m.st.Ix.Env.ID, planID(t, e, name)); err != nil {
		t.Fatal(err)
	}
}

func planID(t *testing.T, e *testkit.Env, name string) int64 {
	t.Helper()
	p, err := e.App.Store.PlanByName(name)
	if err != nil || p == nil {
		t.Fatalf("plan %s: %v", name, err)
	}
	return p.ID
}

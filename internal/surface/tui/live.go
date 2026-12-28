package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// The running game (16 §2.1): every two seconds view.LiveTracker checks the game and reads
// what its log gained. While it runs the status line says so (statusLine), and its errors
// lead their section of Can it run.

const livePoll = 2 * time.Second

type liveTick struct{}

func liveNext() tea.Cmd { return tea.Tick(livePoll, func(time.Time) tea.Msg { return liveTick{} }) }

// pollLive updates the running game; Can it run is rebuilt when its errors changed.
func (m *model) pollLive() {
	m.refreshMemoryCapacity()
	if m.st == nil || m.loadErr != nil {
		return
	}
	if m.followOutsideSwitch() || m.followOutsideScan() {
		return
	}
	l, err := m.liveTr.Update(m.app, m.st)
	if err != nil {
		return // the next poll tries again
	}
	if liveKey(l) != liveKey(m.live) {
		m.live = l
		m.composeNeeds()
		return
	}
	m.live = l
}

func liveKey(l *view.Live) string {
	if l == nil {
		return ""
	}
	k := l.Owner + "\n" + l.Blocked + "\n"
	for _, it := range l.Items {
		k += it.Text + "\n"
	}
	return k
}

// followOutsideSwitch: another process (`archo env use`, `archo plan use`, the window) chose
// another current Game Config, or another current list while the editor shows the current
// one; the TUI switches with it as E and the list switch do, unless it was opened with --env
// (16 §9.1). A list the player opened here stays open (07 §1.3), as in the window (VM V2
// 2026-12-15: Start followed `archo plan use` and the list page kept the old list).
func (m *model) followOutsideSwitch() bool {
	if m.app.EnvName != "" || m.st.Ix == nil || m.st.Ix.Env == nil {
		return false
	}
	cur, err := m.app.Store.CurrentEnv()
	if err != nil || cur == nil {
		return false
	}
	if cur.ID != m.st.Ix.Env.ID {
		m.reload()
		m.switched()
		m.say(sayOK, Tf("Switched to %s", cur.Name))
		return true
	}
	if m.app.PlanName != "" || m.st.Plan == nil {
		return false
	}
	if m.app.OpenPlan != 0 { // the opened list stays; the top bar names the one that launches now
		m.readLaunches()
		return false
	}
	id := m.app.Store.CurrentPlanID(cur.ID)
	if id == 0 || id == m.st.Plan.ID {
		return false
	}
	p, err := m.app.Store.PlanByID(id)
	if err != nil || p == nil {
		return false
	}
	// as planChanged, on the page the player is on
	m.clearSel()
	m.navStale()
	m.reload()
	m.switched()
	m.say(sayOK, Tf("Switched to %s", p.Name))
	return true
}

// followOutsideScan: another process (the window, `archo scan`) ended a scan: the columns read
// again, on the rows the player is on (Linux round 13: a Mod installed meanwhile stayed "not
// installed" until a restart).
func (m *model) followOutsideScan() bool {
	if m.scanning || m.lastScanID() == m.scanID {
		return false
	}
	m.navStale()
	m.reload()
	m.detailRef, m.prob.loaded = "", false
	m.scanShown()
	return true
}

// lastScanID is the newest finished scan of the current game, 0 for none.
func (m *model) lastScanID() int64 {
	if m.st == nil || m.st.Ix == nil || m.st.Ix.Env == nil {
		return 0
	}
	sc, _, err := m.app.LastScan(m.st.Ix.Env.GameID)
	if err != nil || sc == nil {
		return 0
	}
	return sc.ID
}

// switched resets what belonged to the previous Game Config after a switch.
func (m *model) switched() {
	for k := range m.cols {
		m.cols[k].cursor, m.cols[k].off, m.cols[k].filter = 0, 0, ""
		m.refilterCol(colKind(k), "")
	}
	m.detailRef, m.prob.loaded = "", false
}

// readLaunches: a list only open here, so the top bar says which one launches (07 §1.3).
func (m *model) readLaunches() {
	m.launches, m.launchesID = "", 0
	if m.app.OpenPlan != 0 && m.st.Plan != nil {
		if p, _ := m.app.Store.CurrentPlan(m.st.Ix.Env.ID); p != nil && p.ID != m.st.Plan.ID {
			m.launches, m.launchesID = p.Name, p.ID
		}
	}
}

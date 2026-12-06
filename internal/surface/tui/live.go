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
	if m.followOutsideSwitch() {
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

// followOutsideSwitch: another process (`archo env use`, the window) chose another current
// Game Config; the TUI switches with it as E does, unless it was opened with --env (16 §9.1).
func (m *model) followOutsideSwitch() bool {
	if m.app.EnvName != "" || m.st.Ix == nil || m.st.Ix.Env == nil {
		return false
	}
	cur, err := m.app.Store.CurrentEnv()
	if err != nil || cur == nil || cur.ID == m.st.Ix.Env.ID {
		return false
	}
	m.reload()
	m.switched()
	m.say(sayOK, Tf("switched to %s", cur.Name))
	return true
}

// switched resets what belonged to the previous Game Config after a switch.
func (m *model) switched() {
	for k := range m.cols {
		m.cols[k].cursor, m.cols[k].off, m.cols[k].filter = 0, 0, ""
		m.refilterCol(colKind(k), "")
	}
	m.detailRef, m.prob.loaded = "", false
}

package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Start (16 §2.3, §9.1) in the terminal, kept simple: the current list (the one launched),
// its game and version, how it stands, the last run, the most likely trouble, and ▶ launch game.
// The data is the window's view.Home for the current list; the rows of the other lists,
// packs and games, the changes line and the picture are the window's only. The editor's L
// comes here first, and L or enter here launches (16 §2.5).

type homeState struct {
	data    *view.Home
	err     error
	loading bool
	seq     int
	key     string
}

// openHome shows Start and reads its data on a session of its own.
func (m *model) openHome() tea.Cmd {
	m.tab, m.full, m.insp, m.panel = tabHome, false, nil, nil
	h := &m.home
	key := m.pageKey()
	if h.data != nil && h.key == key {
		return nil
	}
	h.seq++
	h.loading = true
	seq, scope := m.home.seq, m.pageScope()
	// A database write during the read does not drop it (V2 #5 of the VM round 2026-12-02:
	// on a 427-Mod list the read takes about a second, and a running game's records wrote
	// in every one, so Start kept the previous list for minutes). The read began after that
	// list changed; it keeps the key it began with, so the next visit reads again.
	valid := func(m *model) bool { return m.home.seq == seq && m.tab == tabHome && m.pageScope() == scope }
	return m.bgWhen(valid, func(a *app.App) func(m *model) tea.Cmd {
		// the page is about the current list, whichever list the editor has open (07 §1.3)
		a.OpenPlan, a.PlanName = 0, ""
		data, err := homeOf(a)
		return func(m *model) tea.Cmd {
			m.home.data, m.home.err, m.home.loading = data, err, false
			m.home.key = key
			if row := m.homeRow(); row != nil && row.Memory != nil && (!row.Memory.Assessment.Estimated || row.Memory.Assessment.Stale) {
				return m.startMemoryEstimateAt(row.Plan, row.EnvName)
			}
			return nil
		}
	})
}

// homeOf builds the page from what is stored: no analysis and no log parse is started.
func homeOf(a *app.App) (*view.Home, error) {
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, nil
	}
	ps, err := a.Problems(false, nil)
	if err != nil {
		return nil, err
	}
	plans, err := view.PlanRows(a)
	if err != nil {
		return nil, err
	}
	return view.BuildLaunchFromState(a, st, view.BuildNeeds(a, st, ps), plans), nil
}

// goLaunch is the editor's L (and the palette's launch game): the list in the editor becomes
// the current one, then Start opens with ▶ launch game under the cursor (16 §2.5).
func (m *model) goLaunch() tea.Cmd {
	if m.launches != "" && m.st != nil && m.st.Plan != nil {
		if _, _, err := view.UsePlan(m.app, m.st.Plan.ID); err != nil {
			m.say(sayFail, m.humanize(err.Error()))
			return nil
		}
		m.reload()
	}
	return m.openHome()
}

// homeRow is the current list's row.
func (m *model) homeRow() *view.HomeRow {
	if m.home.data == nil {
		return nil
	}
	for i := range m.home.data.Rows {
		r := &m.home.data.Rows[i]
		if r.Kind == view.RowPlan && r.Current && !r.OtherEnv {
			return r
		}
	}
	return nil
}

func (m *model) homeKey(s string) tea.Cmd {
	switch s {
	case "esc":
		m.tab = tabList
		return m.requestDetail()
	case "L", "enter":
		if why := m.launchRefusal(); why != "" {
			// the page draws no launch button now; the key does nothing either, and the
			// editor keeps the list it has open (GUI home.js: running() returns)
			m.say(sayInfo, why)
			return nil
		}
		if m.launches != "" {
			// the editor shows another list: launching plays the current one, so the
			// editor goes back to it first (what plays is what it shows)
			if cur := m.launchesID; cur != 0 {
				if _, err := view.OpenPlan(m.app, cur); err != nil {
					m.say(sayFail, m.humanize(err.Error()))
					return nil
				}
				m.planChanged("")
				m.tab = tabHome
			}
		}
		cmd := m.listAction(view.ListLaunch)
		if m.panel != nil {
			return cmd
		}
		return tea.Batch(cmd, m.openHome())
	case "w":
		if m.launches != "" || m.unsaved == 0 {
			return nil
		}
		cmd := m.listAction(view.ListSave)
		return tea.Batch(cmd, m.openHome())
	case "P":
		return m.choosePlan()
	}
	return nil
}

// launchRefusal says why launching is off while a game runs or another Game Config's game
// blocks it, or "" when L can launch.
func (m *model) launchRefusal() string {
	l := m.live
	switch {
	case l == nil:
		return ""
	case l.Blocked != "":
		return l.Blocked
	case l.Running:
		return Tf("a game is already running (%s)", view.LiveText(l))
	}
	return ""
}

// homeLines draws the page in n lines.
func (m *model) homeLines(n int) []string {
	h := &m.home
	var out []string
	add := func(s string) { out = append(out, s) }
	switch {
	case h.err != nil:
		add("  " + sErrS.Render(m.humanize(h.err.Error())))
		return out
	case h.data == nil:
		add("  " + sDimS.Render(T("Loading…")))
		return out
	}
	r := m.homeRow()
	if r == nil {
		add("  " + sDimS.Render(T("No game config")))
		return out
	}
	add("  " + sBold.Render(r.Name))
	add("")
	// labels in one column as wide as the longest, and everything below them on the value
	// column (16 §7 grid)
	lw := 0
	for _, s := range []string{"Game config", "List", "Last game"} {
		lw = max(lw, width.StringWidth(T(s)))
	}
	label := func(s string) string { return sDimS.Render(fit(T(s), lw)) + "  " }
	indent := strings.Repeat(" ", lw+2)
	ver := sText.Render(r.EnvName) // the full version: the chip's short one says less
	if r.GameVersion != "" {
		ver += "  " + sDimS.Render(r.GameVersion)
	}
	add("  " + label("Game config") + ver)
	state := sText.Render(r.State)
	if r.Level == view.LevelBad {
		state = sErrS.Render(r.State)
	}
	add("  " + label("List") + sText.Render(r.Facts) + "  " + state)
	if h.data.MissingLog != "" {
		for _, line := range wrap(h.data.MissingLog, max(1, m.w-2)) {
			add("  " + sSecond.Render(line))
		}
	}
	if d := h.data; d.LastRun != "" {
		errs := T("No errors")
		switch {
		case d.LastRunErrors > 0:
			errs = Tf("%d errors", d.LastRunErrors)
		case d.LastRunWarnings == 1:
			errs = T("1 warning")
		case d.LastRunWarnings > 1:
			errs = Tf("%d warnings", d.LastRunWarnings)
		case d.LastRunPending:
			errs = T("Not checked yet")
		}
		add("  " + label("Last game") + sText.Render(d.LastRun) + "  " + sText.Render(errs))
	}
	if l := h.data.Launch; l != nil && l.Text != "" {
		add("")
		add("  " + indent + sWarnS.Render(ic.warn+" "+Tf("watch for: %s", l.Text)) + "   " + sBold.Render("@"))
	}
	add("")
	// the launch action is the page's one solid block: a pill (16 §7 principle 4)
	launchLabel, launchStyle := T("Launch the game"), sAccent
	if r.Memory != nil {
		switch r.Memory.Assessment.RAMSeverity {
		case "severe":
			launchLabel, launchStyle = T("Launch with RAM risk"), sErrS
		case "warning":
			launchLabel, launchStyle = T("Launch with limited RAM"), sWarnS
		}
	}
	if m.launchRefusal() != "" {
		for _, line := range wrap(view.LiveText(m.live), max(1, m.w-2)) {
			add("  " + sSecond.Render(line))
		}
		return out
	}
	add("  " + indent + launchStyle.Background(cPill).Bold(true).Render("  "+ic.play+" "+launchLabel+"   ") + sPill.Bold(true).Render("L") + sPill.Render("  "))
	if r.Unsaved > 0 && m.launches == "" {
		add("  " + indent + sSecond.Render("  "+Tf("save %d changes", r.Unsaved)) + "  " + sBold.Render("w"))
	}
	return out
}

func (m *model) homePairs() [][2]string {
	var pairs [][2]string
	if m.launchRefusal() == "" {
		pairs = append(pairs, [2]string{"L", T("Launch")})
	}
	if r := m.homeRow(); r != nil && r.Unsaved > 0 && m.launches == "" {
		pairs = append(pairs, [2]string{"w", T("Save")})
	}
	return append(pairs, [2]string{"P", T("Lists")}, [2]string{"@", T("Diagnostics")}, [2]string{"esc", T("Back")}, [2]string{"?", T("All keys")})
}

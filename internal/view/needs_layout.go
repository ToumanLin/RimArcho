package view

import (
	"slices"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
)

// How Can it run lays its items out (16 §2.4, §5): what merges into the sort item, what the
// two columns say about each other, and what other pages handle.

// mergeIntoSort: order cycles are what sorting settles anyway. With a counted item that
// sorts (S) a cycle is a line of that item (Also), its list of requirements one of its
// actions, and it is shown inside it (Into); without one it is a hint of its own. The weak
// order preferences are always a hint of their own, whose details explain each and offer
// to make it the player's rule (GitHub #82). Call after identifyNeed: Into is the host's ID.
func mergeIntoSort(items []Need) {
	host := slices.IndexFunc(items, func(it Need) bool {
		return it.Counted && it.Section <= SectionBefore && slices.ContainsFunc(it.Actions, func(a Action) bool { return a.Kind == ActSort })
	})
	for i := range items {
		it := &items[i]
		if i == host || it.Group != GroupList {
			continue
		}
		weak := it.code == "order.violated" && !it.Counted
		cycle := it.code == "order.cycle"
		if !weak && !cycle {
			continue
		}
		if host < 0 || weak {
			it.Section = SectionHint
			continue
		}
		h := &items[host]
		h.Also = append(h.Also, Tf("Cycle of %d mods settled by priority · %s", len(it.Mods), it.Why))
		for _, a := range it.Actions {
			if a.Kind == ActList {
				a.Key = "v"
				a.Label = T("Show the cycle")
				h.Actions = append(h.Actions, a)
			}
		}
		it.Into = h.ID
	}
	if host >= 0 && len(items[host].Also) > 0 {
		identifyNeed(&items[host]) // the actions it took over get their ids
	}
}

// relateNeeds links the last run's error groups with the left column's items about the
// same mod: a dependency it needs (dep.*'s RequiredBy) or a shared-log hint about it.
func relateNeeds(items []Need) {
	for i := range items {
		lg := &items[i]
		if lg.Group != GroupLastRun || len(lg.Mods) == 0 || lg.Dim {
			continue
		}
		subj := lg.Mods[0]
		for j := range items {
			o := &items[j]
			if !needAbout(o, subj) {
				continue
			}
			o.Related = append(o.Related, Related{ID: lg.ID, Text: Tf("Last run: %s", needLine(*lg))})
			o.RunErrors += lg.Errors
			lg.Related = append(lg.Related, Related{ID: o.ID, Text: Tf("Related: %s", needLine(*o))})
		}
	}
}

// RunSummary is the last run on Can it run (16 §2.4): how many errors, and the Mods that
// logged the most. Each Mod says what its errors mean and shows the most frequent one, so
// the block answers "does it matter" without the game log; it opens the log at the Mod's
// first cluster.
type RunSummary struct {
	Errors int `json:"errors"`
	// Warnings: the run's logged lines RimArcho rates below errors (a failed patch, a missing
	// reference: the game goes on without that content). Without errors the block counts
	// them, never "No errors last run" after a log with such lines.
	Warnings int      `json:"warnings,omitempty"`
	Mods     []RunMod `json:"mods,omitempty"`
	More     int      `json:"more,omitempty"` // Mods with errors beyond Mods (past runSummaryCap)
	// Changed: the list was edited since that run (LogRun.Changed). The run's errors are
	// still what happened last time, so the block shows them, with Note saying so; they
	// count nowhere and promote no item. NoRun: the newest log is another list's, a pack's
	// or another game's, so there is no verdict on this list: never "No errors last run".
	Changed bool   `json:"changed,omitempty"`
	NoRun   bool   `json:"noRun,omitempty"`
	Note    string `json:"note,omitempty"`
}

// staleRun fills the run summary when no current log describes the list (16 §2.4): from
// the log of a run before the list was edited, or as "no run on record".
func staleRun(a *app.App, st *app.LoadoutState, ps *app.ProblemSet, n *Needs) {
	var run *app.LogRun
	for _, r := range ps.Logs {
		if !r.Stale() && !r.ModTime.IsZero() {
			return
		}
		if run == nil && r.Stale() {
			run = r
		}
	}
	if run == nil {
		return
	}
	if !run.Changed || run.OtherGame || run.OtherRun {
		n.Run = &RunSummary{NoRun: true, Note: T("The last run was not of this list")}
		return
	}
	by := map[string][]*app.Problem{}
	var ids []string
	for _, p := range ps.Stale {
		if p.Log == nil || p.Log.Path != run.Path || p.Severity != finding.Error && p.Severity != finding.Warning {
			continue
		}
		id := p.SubjectInstance()
		if by[id] == nil {
			ids = append(ids, id)
		}
		by[id] = append(by[id], p)
	}
	sort.Strings(ids)
	name := func(id string) string { return TokName(st, finding.Inst(id)) }
	when := ShortDate(run.ModTime) + " " + run.ModTime.In(a.Loc).Format("15:04")
	var items []Need
	for _, id := range ids {
		nm := T("Unknown source")
		if id != "" {
			nm = name(id)
		}
		for _, it := range lastRunNeeds(nm, by[id], when, id != "") {
			if id != "" {
				it.Mods = []string{id}
			}
			items = append(items, it)
		}
	}
	sum := runSummary(items, name)
	sum.Changed, sum.Note = true, T("The list has changed since that run")
	for i := range sum.Mods {
		// another copy of it (a locked version, a Mods/ folder) keeps it in the list
		if m := &sum.Mods[i]; m.ID != "" && st.Position(m.ID) == 0 && !copyEnabled(st, m.ID) {
			m.Gone = true
		}
	}
	n.Run = sum
	n.LastRunDay = ShortDate(run.ModTime)
	n.LastRun = T("the list") + "  " + when
}

// copyEnabled: the list has a copy of id's Mod, by lineage or package ID.
func copyEnabled(st *app.LoadoutState, id string) bool {
	lin, m := st.LineageOf(id), st.Ix.ByID[id]
	for _, e := range st.List {
		if o := st.Ix.ByID[e.Instance]; o != nil && (lin != "" && st.LineageOf(o.ID) == lin || m != nil && strings.EqualFold(o.PackageID, m.PackageID)) {
			return true
		}
	}
	return false
}

// RunMod is one Mod of the last run: its errors over every phase of the run.
type RunMod struct {
	Name   string  `json:"name"`
	ID     string  `json:"id,omitempty"` // instance id; "" for errors without a source
	Errors int     `json:"errors"`
	Action *Action `json:"action,omitempty"`
	// Kind is the class of most of its errors (logs.Class*), Means what that costs the
	// player, Sample the most frequent error's first line.
	Kind   string `json:"kind,omitempty"`
	Means  string `json:"means,omitempty"`
	Sample string `json:"sample,omitempty"`
	// Cause is the item of the list about this Mod (relateNeeds), when there is one: what
	// to handle so the errors go away.
	Cause *Related `json:"cause,omitempty"`
	// Gone: the Mod is no longer enabled in the list (a run before the list was edited).
	Gone bool `json:"gone,omitempty"`

	kinds   map[string]int
	sampleN int
	fix     string
}

// RunShown is how many Mods the last-run block names before "and N more", which opens the
// rest in place; runSummaryCap is how many the summary carries at all.
const (
	RunShown      = 4
	runSummaryCap = 60
)

// runSummary adds up the last run's counted error groups by Mod, most errors first.
func runSummary(items []Need, name func(id string) string) *RunSummary {
	out := &RunSummary{}
	at := map[string]int{}
	for i := range items {
		it := &items[i]
		if it.Group == GroupLastRun && it.Counted && !it.Dim {
			out.Warnings += it.runWarns
		}
		if it.Group != GroupLastRun || !it.Counted || it.Dim || it.Errors == 0 {
			continue
		}
		id := ""
		if len(it.Mods) > 0 {
			id = it.Mods[0]
		}
		out.Errors += it.Errors
		j, ok := at[id]
		if !ok {
			j = len(out.Mods)
			at[id] = j
			m := RunMod{ID: id, Name: T("Unknown source")}
			if id != "" {
				m.Name = name(id)
			}
			if len(it.Actions) > 0 {
				act := it.Actions[0]
				m.Action = &act
			}
			out.Mods = append(out.Mods, m)
		}
		m := &out.Mods[j]
		m.Errors += it.Errors
		if m.kinds == nil {
			m.kinds = map[string]int{}
		}
		for k, n := range it.runKinds {
			m.kinds[k] += n
		}
		if it.runSampleN > m.sampleN {
			m.Sample, m.sampleN = it.runSample, it.runSampleN
		}
		if it.runFix != "" {
			m.fix = it.runFix
		}
		if m.Cause == nil {
			for _, r := range it.Related {
				for k := range items {
					if o := &items[k]; o.ID == r.ID && o.Section <= SectionBefore {
						m.Cause = &Related{ID: o.ID, Text: needLine(*o)}
					}
				}
				if m.Cause != nil {
					break
				}
			}
		}
	}
	for i := range out.Mods {
		m := &out.Mods[i]
		for k, n := range m.kinds {
			if n > m.kinds[m.Kind] || n == m.kinds[m.Kind] && (m.Kind == "" || k < m.Kind) {
				m.Kind = k
			}
		}
		if w := logKindMeans[m.Kind]; w != "" {
			m.Means = T(w)
		}
		if m.fix != "" {
			m.Means = m.fix // a crash for a missing library: what to install says what it costs
		}
	}
	sort.SliceStable(out.Mods, func(i, j int) bool { return out.Mods[i].Errors > out.Mods[j].Errors })
	if len(out.Mods) > runSummaryCap {
		out.More = len(out.Mods) - runSummaryCap
		out.Mods = out.Mods[:runSummaryCap]
	}
	return out
}

// needAbout: o is a left-column item about the Mod subj: a dependency subj needs (dep.*'s
// RequiredBy) or a shared-log hint about it. Items merged into another are not.
func needAbout(o *Need, subj string) bool {
	if o.Into != "" {
		return false
	}
	switch o.Section {
	case SectionStart, SectionBefore:
		return strings.HasPrefix(o.code, "dep.") && slices.ContainsFunc(o.RequiredBy, func(r ModOwner) bool { return r.ID == subj })
	case SectionHint:
		return slices.Contains(o.Mods, subj)
	}
	return false
}

func needLine(n Need) string {
	if n.Title != "" {
		return n.Title
	}
	return n.Text
}

// elsewhere counts what another page handles (SectionElsewhere): hidden and locked mods
// in Mod library (searched by their states), out-of-date converted textures in Texture optimisation.
func elsewhere(items []Need) []Elsewhere {
	lib, tex := 0, 0
	for _, it := range items {
		if it.Section != SectionElsewhere {
			continue
		}
		if it.code == "texture.stale" {
			tex++
		} else {
			lib++
		}
	}
	var out []Elsewhere
	if lib > 0 {
		out = append(out, Elsewhere{Page: "library", Count: lib, Text: Tf("%d hidden mods or backup versions in the mod library", lib), Query: "state:hidden state:residue state:updated"})
	}
	if tex > 0 {
		out = append(out, Elsewhere{Page: "textures", Count: tex, Text: Tf("%d mods with outdated converted textures", tex)})
	}
	return out
}

// currentLinksFirst puts the current game's link group first (16 §2.4: the others fold
// into one line); the repair still covers every game.
func currentLinksFirst(items []Need, gameRoot string) {
	key := env.PathKey(realViewPath(gameRoot))
	order := func(gs []LinkGroup) {
		for i := range gs {
			gs[i].Current = env.PathKey(gs[i].Path) == key
		}
		sort.SliceStable(gs, func(i, j int) bool { return gs[i].Current && !gs[j].Current })
	}
	for i := range items {
		order(items[i].LinkGroups)
		for j := range items[i].Actions {
			order(items[i].Actions[j].LinkGroups)
		}
	}
}

// ConclusionIn is what Can it run's conclusion is drawn from (16 §2.4 "The conclusion").
type ConclusionIn struct {
	Counted  int    // counted items of the list
	Start    bool   // one of them is a cannot-start item
	Running  bool   // the game is running
	Checking bool   // the files are being checked
	Never    bool   // the files were never checked
	Failed   bool   // the file check did not finish
	Stale    bool   // the files changed since the check
	Save     string // the last save's level: "error", "warning" or anything else for fine
}

// Conclusion levels: the colour of the conclusion's icon.
const (
	ConcludeErr   = "err"
	ConcludeWarn  = "warn"
	ConcludeHint  = "hint"
	ConcludeOK    = "ok"
	ConcludeMuted = "muted"
)

// Conclusion is Can it run's one-line answer to "will the next launch work" and its level:
// what is counted, then the file check's state, then the last save. "Ready" needs no
// counted item, a finished check of the files as they are, and a save that loads. The
// window's conclude (screens.js) says the same in the same words.
func Conclusion(c ConclusionIn) (text, level string) {
	todo := T("1 to fix before launch")
	if c.Counted != 1 {
		todo = Tf("%d to fix before launch", c.Counted)
	}
	worst := ConcludeWarn
	if c.Start {
		worst = ConcludeErr
	}
	switch {
	case c.Running && c.Counted > 0:
		return Tf("Game running · %s", todo), ConcludeOK
	case c.Running:
		return T("Game running"), ConcludeOK
	case c.Counted > 0 && c.Checking:
		return Tf("%s (so far)", todo), worst
	case c.Counted > 0:
		return todo, worst
	case c.Checking:
		return T("List OK so far"), ConcludeMuted
	case c.Never:
		return T("List OK · files not checked"), ConcludeHint
	case c.Failed:
		return T("List OK · file check unfinished"), ConcludeWarn
	case c.Stale:
		return T("List OK · files changed since check"), ConcludeHint
	case c.Save == "error":
		return T("Runs · last save won't load cleanly"), ConcludeWarn
	case c.Save == "warning":
		return T("Runs · last save loses content"), ConcludeWarn
	}
	return T("Ready"), ConcludeOK
}

// AutoFixCount is how many items fix automatically (F) resolves: required mods that are installed but
// not enabled (CompleteDependencies enables them), and the sort it runs after (16 §5).
// 0: there is nothing it can fix, and the action is not offered.
func AutoFixCount(items []Need) int {
	enable, sorts := 0, 0
	for _, it := range items {
		if !it.Counted || it.Into != "" {
			continue
		}
		for _, a := range it.Actions {
			switch {
			case a.Kind == ActEnable && it.Target != "":
				enable++
			case a.Kind == ActSort:
				sorts++
			}
		}
	}
	if enable == 0 {
		return 0
	}
	return enable + sorts
}

// Rail is what Can it run's status blocks show beyond the Needs (16 §2.4): Mod updates and
// the security scan's coverage. The blocks are always there, also with nothing to report;
// it is built apart from BuildNeeds, which every list's check calls.
type Rail struct {
	Updates  RailUpdates  `json:"updates"`
	Security RailSecurity `json:"security"`
}

// RailUpdates: what changed in the list's Mods since it was last played (modchanges, the
// Launch page's line), and the subscriptions with an update waiting (the last automatic
// check's count).
type RailUpdates struct {
	Changed   int    `json:"changed"`
	Attention int    `json:"attention"`
	Since     string `json:"since"` // "since last played" / "since the last scan"
	NoScan    bool   `json:"noScan,omitempty"`
	Pending   int    `json:"pending"`
	Checked   string `json:"checked,omitempty"` // when updates were last looked for
}

// RailSecurity: how many of the list's Mods the scan has read. Its findings are the list's
// security.* items.
type RailSecurity struct {
	Read int `json:"read"`
	Mods int `json:"mods"`
}

// BuildRail reads the rail's own data: counts only, no file lists.
func BuildRail(a *app.App, st *app.LoadoutState) *Rail {
	r := &Rail{}
	if st == nil {
		return r
	}
	h := ChangeHome(a, st)
	r.Updates = RailUpdates{Changed: h.Count, Attention: h.Launch, NoScan: h.NoScan, Since: T("since the last scan")}
	if h.Played {
		r.Updates.Since = T("since last played")
	}
	if s := a.AutomaticStatus("mods"); !s.Checked.IsZero() {
		r.Updates.Pending, r.Updates.Checked = s.Pending, ShortDate(s.Checked)
	}
	r.Security.Read, r.Security.Mods = a.SecurityCoverage(st)
	return r
}

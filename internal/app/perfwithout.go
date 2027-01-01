package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// "How much faster without this Mod" (19 §10.1): a side of a comparison can be a plan with
// some Mods left out. That list exists for the runs only: no plan is made or changed.

// PerfWithoutMod is one Mod of the plan that the side leaves out or could.
type PerfWithoutMod struct {
	ID, Name string
	// Lib is its copy in the library, whose preview picture stands for it.
	Lib string
	// Out: the side runs without it.
	Out bool
}

// PerfWithout is what leaving Mods out of a plan comes to.
type PerfWithout struct {
	// Listed is how many Mods the plan has.
	Listed int
	// Asked are the Mods named, as far as the plan has them; Gone the ones it does not have.
	Asked []PerfWithoutMod
	Gone  []string
	// Needs are the Mods that would lack a required Mod: left out too, unless kept.
	Needs []PerfWithoutMod
	// Family are the other parts of the Mod named first (same author, same package ID up to
	// its last part): they stay unless named too.
	Family []PerfWithoutMod
}

// OutIDs are the packageIds of every Mod the side runs without.
func (w *PerfWithout) OutIDs() (ids []string) {
	for _, l := range [][]PerfWithoutMod{w.Asked, w.Needs} {
		for _, m := range l {
			if m.Out {
				ids = append(ids, m.ID)
			}
		}
	}
	return ids
}

// leaveOut reads what leaving out without, but keeping keep, comes to in st's list.
func (a *App) leaveOut(st *LoadoutState, without, keep []string) (*PerfWithout, error) {
	w := &PerfWithout{Listed: len(st.List)}
	byPkg := map[string]*store.Mod{}
	var list []*store.Mod
	for _, e := range st.List {
		if m := st.Ix.ByID[e.Instance]; m != nil {
			byPkg[normPkg(m.PackageID)] = m
			list = append(list, m)
		}
	}
	asked, kept := map[string]bool{}, map[string]bool{}
	var ids []string
	for _, id := range without {
		m := byPkg[normPkg(id)]
		switch {
		case m == nil:
			w.Gone = append(w.Gone, id)
		case !asked[m.ID]:
			asked[m.ID] = true
			ids = append(ids, m.ID)
			w.Asked = append(w.Asked, PerfWithoutMod{m.PackageID, m.DisplayName(), m.ID, true})
		}
	}
	if len(ids) == 0 {
		return w, nil
	}
	for _, id := range keep {
		if m := byPkg[normPkg(id)]; m != nil && !asked[m.ID] {
			kept[m.ID] = true
		}
	}
	d, err := a.NewDependents(st)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, m := range d.OfBut(ids, kept) {
		out[m.ID] = true
	}
	needs := map[string]bool{}
	for _, m := range d.Of(ids) { // with the kept ones, so that they can be taken out again
		needs[m.ID] = true
		w.Needs = append(w.Needs, PerfWithoutMod{m.PackageID, m.DisplayName(), m.ID, out[m.ID]})
	}
	for _, m := range list {
		if m.ID != ids[0] && !needs[m.ID] && sameFamily(m, st.Ix.ByID[ids[0]]) {
			w.Family = append(w.Family, PerfWithoutMod{m.PackageID, m.DisplayName(), m.ID, asked[m.ID]})
		}
	}
	return w, nil
}

// sameFamily: two parts one Mod was split into, such as studio.ui.bills and studio.ui.work:
// the same author, and package IDs that are the same up to the last part.
func sameFamily(x, y *store.Mod) bool {
	stem := func(m *store.Mod) string {
		id := normPkg(m.PackageID)
		if strings.Count(id, ".") < 2 { // author.mod: everything of one author is no family
			return ""
		}
		return id[:strings.LastIndex(id, ".")]
	}
	author := func(m *store.Mod) string { return strings.ToLower(strings.TrimSpace(m.Authors)) }
	sx, sy := stem(x), stem(y)
	same := sx != "" && sx == sy || sx != "" && sx == normPkg(y.PackageID) || sy != "" && sy == normPkg(x.PackageID)
	return same && author(x) == author(y)
}

// PerfWithoutOf is what side s leaves out, in the plan as it is now.
func (a *App) PerfWithoutOf(s PerfSideSpec) (*PerfWithout, error) {
	prev := a.EnvName
	if s.Env != "" {
		a.EnvName = s.Env
		defer func() { a.EnvName = prev }()
	}
	st, err := a.testRunPlan(s.Plan)
	if err != nil {
		return nil, err
	}
	return a.leaveOut(st, s.Without, s.Keep)
}

// perfWithout is st without the Mods s leaves out. Every one it names has to be there: a
// side that is the same list after all would only look like an answer.
func (a *App) perfWithout(st *LoadoutState, s PerfSideSpec) (*LoadoutState, error) {
	if len(s.Without) == 0 {
		return st, nil
	}
	w, err := a.leaveOut(st, s.Without, s.Keep)
	if err != nil {
		return nil, err
	}
	if len(w.Gone) > 0 {
		return nil, fmt.Errorf("%s does not have %s, so there is nothing to compare", PlanRef(st.Plan), strings.Join(w.Gone, ", "))
	}
	c := st.without(w.OutIDs())
	if lagNeedsMonitor(st) == nil && lagNeedsMonitor(c) != nil {
		return nil, fmt.Errorf("Archo Monitor measures the test and would be left out with %s", w.Asked[0].Name)
	}
	return c, nil
}

// without is st with the Mods of ids left out of its list, for a test run: nothing is saved.
func (st *LoadoutState) without(ids []string) *LoadoutState {
	out := map[string]bool{}
	for _, id := range ids {
		out[normPkg(id)] = true
	}
	c := *st
	c.leftOut = out
	c.List = slices.DeleteFunc(st.List.Clone(), func(e loadout.Entry) bool {
		m := st.Ix.ByID[e.Instance]
		return m != nil && out[normPkg(m.PackageID)]
	})
	return &c
}

// perfListRef is the reference a test run takes for plan without the Mods of ids. It lives
// as long as this App and is no name a plan can have (checkPlanName).
func (a *App) perfListRef(plan string, ids []string) string {
	if len(ids) == 0 {
		return plan
	}
	ref := "without\x00" + plan
	a.perfLists = map[string]perfDerived{ref: {plan, ids}}
	return ref
}

// perfDerived is a plan with Mods left out (perfListRef).
type perfDerived struct {
	plan string
	out  []string
}

// PerfWithoutResult is the answer of a comparison whose side B leaves Mods out: what the
// game gained at speed 3 and, beside it, what the Mods were charged in A. Whether the gain is
// more than noise is the verdict of Speed(PerfSpeed3), as everywhere.
type PerfWithoutResult struct {
	Mods, Also, Kept []PerfListMod // asked for, gone with them, left in although they need one
	// TPS and SavedMs: how much B's median is ahead of A's, in ticks per second and ms a tick.
	TPS, SavedMs float64
	// Charged: A timed a Mod left out (the record lists the costliest); Share of the main thread's time and ChargedMs a
	// tick are theirs together (medians of A's runs).
	Charged          bool
	Share, ChargedMs float64
	// Capped: B ran at the speed the game aimed at, so it may have had time to spare.
	Capped bool
}

// perfAtTarget: a game this close to the speed it aims at is held there, not by its work.
const perfAtTarget = 0.97

func (r *PerfReport) withoutResult(c *PerfComparison) *PerfWithoutResult {
	b := r.Sides[1]
	if len(b.Without) == 0 {
		return nil
	}
	w := &PerfWithoutResult{Mods: b.Without}
	asked := map[string]bool{}
	for _, m := range b.Without {
		asked[normPkg(m.ID)] = true
	}
	out := map[string]bool{}
	for _, m := range c.Diff.OnlyA {
		out[normPkg(m.ID)] = true
		if !asked[normPkg(m.ID)] {
			w.Also = append(w.Also, m)
		}
	}
	for _, m := range b.Mods {
		if slices.ContainsFunc(b.Keep, func(id string) bool { return normPkg(id) == normPkg(m.ID) }) {
			w.Kept = append(w.Kept, m)
		}
	}
	if ch := c.Speed(PerfSpeed3); len(ch.A) > 0 && len(ch.B) > 0 {
		if a, b := median(ch.A), median(ch.B); a > 0 && b > 0 {
			w.TPS, w.SavedMs = b-a, 1000/a-1000/b
			target := median(r.stage(1, PerfSpeed3, func(_, target float64) float64 { return target }))
			w.Capped = target > 0 && b >= perfAtTarget*target
		}
	}
	var ms, shares []float64
	for i := range r.Runs {
		run := &r.Runs[i]
		costs, _, ok := run.modCosts()
		if run.Side != 0 || !ok {
			continue
		}
		sum, share, found := 0.0, 0.0, false
		for id := range out {
			if v, ok := costs[id]; ok {
				sum, found = sum+v, true
			}
		}
		for _, m := range run.Perf.Cost.Mods {
			if out[normPkg(m.ID)] {
				share += m.Share
			}
		}
		if found {
			ms, shares = append(ms, sum), append(shares, share)
		}
	}
	w.Charged, w.ChargedMs, w.Share = len(ms) > 0, median(ms), median(shares)
	return w
}

// PerfListChanged: the list s would run now, before anything is left out, is not the one was
// ran: other Mods, versions or order.
func (a *App) PerfListChanged(s PerfSideSpec, was PerfSide) bool {
	prev := a.EnvName
	if s.Env != "" {
		a.EnvName = s.Env
		defer func() { a.EnvName = prev }()
	}
	st, err := a.testRunPlan(s.Plan)
	if err != nil {
		return true
	}
	d := diffSides(PerfSide{Mods: was.Mods}, PerfSide{Mods: a.perfList(st)})
	return len(d.OnlyA)+len(d.OnlyB)+len(d.Versions) > 0 || d.Order
}

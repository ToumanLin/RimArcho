package view

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// Performance reports (16 §2.4.1, 19 §10.1): the kept reports as a list, and one of them as
// its page. What changed follows app.ComparePerf's rule; the words here never say more.

// PerfList is the page's list.
type PerfList struct {
	// Supported: the current Game Config can be analysed; Why not.
	Supported bool          `json:"supported"`
	Why       string        `json:"why,omitempty"`
	Rows      []PerfRow     `json:"rows"`
	Running   *PerfProgress `json:"running,omitempty"`
}

// PerfRow is one report in the list. Bars are each side's ticks per second at speed 3, the
// last one the side the result speaks of.
type PerfRow struct {
	ID     string    `json:"id"`
	Kind   string    `json:"kind"`
	Name   string    `json:"name"`
	Sub    string    `json:"sub,omitempty"` // its save, when the name does not say it
	What   string    `json:"what"`
	Bars   []PerfBar `json:"bars"`
	Result string    `json:"result"`
	Level  string    `json:"level,omitempty"` // ok, warn, bad or "" (nothing to judge)
	When   string    `json:"when"`
	Pinned bool      `json:"pinned,omitempty"`
	Opened bool      `json:"opened,omitempty"`
}

// PerfBar is one side's bar: Frac of the tallest in the list, so every bar in it compares.
type PerfBar struct {
	Frac float64 `json:"frac"`
	Tip  string  `json:"tip"`
}

// PerfListOf is the list for the current Game Config's page; every Game Config's reports are
// in it.
func PerfListOf(a *app.App, gameVersion string) *PerfList {
	l := &PerfList{Supported: true, Rows: []PerfRow{}}
	if ok, _ := app.LagSupported(gameVersion); !ok {
		l.Supported, l.Why = false, T("Needs RimWorld 1.7: older versions have no built-in profiler")
	}
	reports, top := a.PerfReports(), 0.0
	for _, s := range reports {
		for _, x := range s.Sides {
			top = math.Max(top, x.TPS)
		}
	}
	for _, s := range reports {
		l.Rows = append(l.Rows, perfRow(a, s, top))
	}
	return l
}

func perfWhen(a *app.App, at time.Time) string {
	return ShortDate(at) + " " + at.In(a.Loc).Format("15:04")
}

func perfRow(a *app.App, s app.PerfSummary, top float64) PerfRow {
	r := PerfRow{ID: s.ID, Kind: s.Kind, Name: s.Title, When: perfWhen(a, s.At), Pinned: s.Pinned, Opened: s.Opened}
	for i, x := range s.Sides {
		b := PerfBar{}
		if top > 0 {
			b.Frac = x.TPS / top
		}
		b.Tip = joinFacts(perfTag(s.Kind, i), x.Save, x.Plan, Tf("%s ticks/s", perfNum(x.TPS)))
		r.Bars = append(r.Bars, b)
	}
	if s.Named && len(s.Sides) > 0 {
		r.Sub = s.Sides[0].Save
	}
	switch s.Kind {
	case app.PerfCompare:
		r.What = perfWhat(s)
		r.Result, r.Level = perfResult(s.Change)
		if s.NewErrors > 0 {
			r.Level = "bad"
			r.Result = joinFacts(r.Result, Tf("%d new errors", s.NewErrors))
		}
	case app.PerfGrowth:
		r.What = Tf("%d saves", len(s.Sides))
		r.Result, r.Level = perfTrendText(s.Trend.Verdict)
	default:
		r.What = T("One run")
		if r.Bars[0].Frac > 0 {
			r.Result = Tf("%s ticks/s", perfNum(s.Sides[0].TPS))
		} else {
			r.Result = T("No measurement")
		}
	}
	if s.Done < s.Asked {
		r.What = joinFacts(r.What, Tf("%d of %d runs", s.Done, s.Asked))
	}
	return r
}

// perfTag is a side's letter; a growth report's sides are its saves.
func perfTag(kind string, i int) string {
	if kind == app.PerfCompare {
		return string(rune('A' + i))
	}
	return ""
}

// perfWhat says what a comparison's sides differ in.
func perfWhat(s app.PerfSummary) string {
	if len(s.Sides) != 2 {
		return ""
	}
	a, b := s.Sides[0], s.Sides[1]
	switch {
	case a.Env != b.Env:
		return a.Env + " / " + b.Env
	case a.Plan != b.Plan:
		return a.Plan + " / " + b.Plan
	case a.Save != b.Save:
		return a.Save + " / " + b.Save
	case len(s.Without) > 0:
		return perfWithoutName(s.Without)
	}
	if s.Changed {
		return T("Mods or their versions")
	}
	return T("The same on both sides")
}

// perfResult is a comparison's result at speed 3 in a few words.
func perfResult(c app.PerfChange) (text, level string) {
	switch c.Verdict {
	case "up":
		return Tf("B %s faster", pctText(c.Change)), "ok"
	case "down":
		return Tf("B %s slower", pctText(-c.Change)), "bad"
	case "same":
		return T("No difference found"), "ok"
	case "unsure":
		return T("Not enough runs"), ""
	case "target":
		return T("Not comparable"), ""
	}
	if len(c.A)+len(c.B) > 0 { // stopped before the other side had a run
		return T("Results from one side only"), "warn"
	}
	return T("No measurement"), "warn"
}

func perfTrendText(verdict string) (text, level string) {
	switch verdict {
	case "down":
		return T("Getting slower"), "warn"
	case "up":
		return T("Getting faster"), "ok"
	case "same":
		return T("No clear trend"), "ok"
	case "unsure":
		return T("Not enough runs"), ""
	}
	return T("No measurement"), "warn"
}

// PerfPage is one report as its page: One, Compare or Growth by its kind. Ref opens it again
// (a report's id, or two joined by "+").
type PerfPage struct {
	Ref    string `json:"ref"`
	ID     string `json:"id,omitempty"` // "" two reports side by side: not a kept one
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Lead   string `json:"lead,omitempty"`
	Pinned bool   `json:"pinned,omitempty"`
	Opened bool   `json:"opened,omitempty"`
	// Findings are the few sentences on top (a single run has its own conclusions).
	Findings []PerfFinding     `json:"findings,omitempty"`
	One      *PerfReport       `json:"one,omitempty"`
	Compare  *PerfCompareView  `json:"compare,omitempty"`
	Growth   []PerfGrowthPoint `json:"growth,omitempty"`
	// Runs: the runs in order, for the small marks that open one on its own.
	Runs []PerfRunMark `json:"runs,omitempty"`
	// Again is the setup that made it, for another run; nil when it was not made here.
	Again *app.PerfSpec `json:"again,omitempty"`
}

// PerfFinding is one sentence with what it rests on.
type PerfFinding struct {
	Level string `json:"level"` // ok, warn, bad, info
	Text  string `json:"text"`
	Note  string `json:"note,omitempty"`
}

// PerfRunMark is one run: its side, and why it failed.
type PerfRunMark struct {
	Tag    string `json:"tag"`
	Side   int    `json:"side"`
	Failed bool   `json:"failed,omitempty"`
	Tip    string `json:"tip"`
}

// PerfCompareView is a comparison's charts.
type PerfCompareView struct {
	A      PerfSideView    `json:"a"`
	B      PerfSideView    `json:"b"`
	Speeds []PerfSpeedRow  `json:"speeds"`
	Mods   []PerfModPair   `json:"mods,omitempty"`
	More   int             `json:"more,omitempty"` // timed Mods not in Mods
	Errors []PerfErrorItem `json:"errors,omitempty"`
	// Cost: what the Mods B leaves out were charged, and what leaving them out saved.
	Cost []PerfCostBar `json:"cost,omitempty"`
}

// PerfSideView names a side: Label what it has of its own, Facts everything it ran with.
type PerfSideView struct {
	Label string    `json:"label"`
	Facts []LagFact `json:"facts"`
	// Ran: it has a run, finished or failed, so it has a report of its own to open.
	Ran bool `json:"ran"`
}

// PerfSpeedRow is one game speed: a dot for every run on one scale from 0 to the fastest.
type PerfSpeedRow struct {
	Label  string    `json:"label"`
	A      []PerfDot `json:"a"`
	B      []PerfDot `json:"b"`
	Result string    `json:"result"`
	Level  string    `json:"level,omitempty"`
	Tip    string    `json:"tip"`
}

// PerfDot is one run's speed: At on the row's scale (0..1).
type PerfDot struct {
	At  float64 `json:"at"`
	Tip string  `json:"tip"`
}

// PerfModPair is one Mod's time a tick on both sides: FracA and FracB of the largest.
type PerfModPair struct {
	Name  string  `json:"name"`
	ID    string  `json:"id"`
	FracA float64 `json:"fracA"`
	FracB float64 `json:"fracB"`
	Delta string  `json:"delta"`
	Level string  `json:"level,omitempty"` // bad or ok when it changed by the rule
	Tip   string  `json:"tip"`
}

// PerfErrorItem is a kind of error only one side had.
type PerfErrorItem struct {
	Tag  string `json:"tag"`
	Text string `json:"text"`
	Mods string `json:"mods,omitempty"`
	Runs string `json:"runs"`
}

// PerfGrowthPoint is one save of a growth report: its median speed 3, At of the fastest, and
// every run's.
type PerfGrowthPoint struct {
	Label string    `json:"label"`
	When  string    `json:"when,omitempty"`
	TPS   float64   `json:"tps"` // 0: no run measured it
	At    float64   `json:"at"`
	Runs  []PerfDot `json:"runs,omitempty"`
	Tip   string    `json:"tip"`
}

// PerfPairsShown is how many Mods a comparison shows, the largest changes first.
const PerfPairsShown = 12

// PerfPageOf builds the page of report r, opened as ref. st gives names to a report from
// before lists were recorded (nil: the packageIds stay).
func PerfPageOf(a *app.App, st *app.LoadoutState, r *app.PerfReport, ref string) *PerfPage {
	p := &PerfPage{Ref: ref, ID: r.ID, Kind: r.Kind, Name: r.Title(), Pinned: r.Pinned, Opened: r.Opened}
	p.Lead = perfWhen(a, r.At)
	if r.Opened {
		p.Lead = joinFacts(p.Lead, T("From a file"))
	}
	names := perfNames(st, r)
	mod := ""
	if len(r.Sides) > 0 {
		mod = perfSpeedMod(r.Sides[0])
		if len(r.Sides[0].Mods) == 0 && st != nil && !r.Opened { // from before lists were recorded
			mod = speedMod(st)
		}
	}
	p.fill(a, r, names, mod)
	if r.ID != "" && !r.Opened {
		p.Again = perfAgain(r)
		if p.One != nil && len(r.Sides[0].Without) == 0 {
			perfCanLeave(p.One.Mods, r.Sides[0])
		}
	}
	return p
}

// perfAgain is the setup of r, with its Game Configs, lists and saves by name.
func perfAgain(r *app.PerfReport) *app.PerfSpec {
	side := func(s app.PerfSide) app.PerfSideSpec {
		spec := app.PerfSideSpec{Env: s.Env, Plan: "plan:" + s.Plan, Save: s.Save, Keep: s.Keep}
		for _, m := range s.Without {
			spec.Without = append(spec.Without, m.ID)
		}
		return spec
	}
	if r.Kind == app.PerfSingle && len(r.Sides[0].Without) > 0 { // side B alone: its list exists only beside A's
		b := side(r.Sides[0])
		return &app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Env: b.Env, Plan: b.Plan, Save: b.Save}, B: b, Times: max(r.Times, 1), Deep: r.Deep}
	}
	spec := &app.PerfSpec{Kind: r.Kind, A: side(r.Sides[0]), Times: max(r.Times, 1), Deep: r.Deep}
	switch r.Kind {
	case app.PerfCompare:
		spec.B = side(r.Sides[1])
	case app.PerfGrowth:
		spec.A.Save = ""
		for _, s := range r.Sides {
			spec.Saves = append(spec.Saves, s.Save)
		}
	}
	return spec
}

func (p *PerfPage) fill(a *app.App, r *app.PerfReport, names map[string]string, mod string) {
	switch r.Kind {
	case app.PerfCompare:
		c := app.ComparePerf(r)
		p.Compare = perfCompareView(a, r, c, names)
		p.Findings = perfCompareFindings(r, c, p.Compare, names)
	case app.PerfGrowth:
		t := app.TrendPerf(r)
		p.Growth = perfGrowth(a, r)
		p.Findings = perfGrowthFindings(r, t)
	default:
		p.One = perfOne(a, r, names, mod)
	}
	p.Findings = append(p.Findings, perfRunFindings(r)...)
	if len(r.Runs) > 1 {
		p.Runs = perfRunMarks(a, r)
	}
}

// perfNames are the Mods' names by packageId: the report's own lists, then st's.
func perfNames(st *app.LoadoutState, r *app.PerfReport) map[string]string {
	names := map[string]string{}
	if st != nil && !r.Opened {
		names = lagNames(st)
	}
	for _, s := range r.Sides {
		for _, m := range s.Mods {
			if m.Name != "" {
				names[strings.ToLower(m.ID)] = m.Name
			}
		}
	}
	return names
}

// perfSpeedMod is speedMod of a report's side.
func perfSpeedMod(s app.PerfSide) string {
	for _, m := range s.Mods {
		if speedMods[strings.TrimSuffix(strings.ToLower(m.ID), "_steam")] {
			return m.Name
		}
	}
	return ""
}

func perfOne(a *app.App, r *app.PerfReport, names map[string]string, mod string) *PerfReport {
	i := 0
	for i < len(r.Runs)-1 && r.Runs[i].Perf == nil {
		i++
	}
	if r.Runs[i].Perf == nil {
		return &PerfReport{}
	}
	var prev *app.LagResult
	if r.ID != "" && !r.Opened {
		prev = a.LagBefore(r.Sides[0].EnvID, r.ID)
	}
	v := perfRunView(a, a.Lag(r, i), prev, names, mod)
	if n := len(r.Runs[i].ErrorKeys); n > 0 {
		v.Facts = append(v.Facts, LagFact{T("Kinds of error"), perfCount(int64(n))})
	}
	return v
}

func perfSideFacts(a *app.App, s app.PerfSide) []LagFact {
	save := s.Save
	if !s.SavedAt.IsZero() {
		save = joinFacts(save, perfWhen(a, s.SavedAt))
	}
	plan := s.Plan
	if len(s.Without) > 0 {
		plan = joinFacts(plan, perfWithoutName(perfModNames(s.Without, nil)))
	}
	if n := len(s.Mods); n > 0 {
		plan = joinFacts(plan, Plural(n, "Mod"))
	}
	return []LagFact{{T("Save file"), save}, {T("List"), plan}, {T("Game Config"), joinFacts(s.Env, s.GameVersion)}}
}

// perfSideLabel is what side i has that the other has not: its Game Config, list or save.
func perfSideLabel(r *app.PerfReport, i int) string {
	s, o := r.Sides[i], r.Sides[1-i]
	var parts []string
	if s.Env != o.Env {
		parts = append(parts, s.Env)
	}
	if s.Plan != o.Plan {
		parts = append(parts, s.Plan)
	}
	if s.Save != o.Save || r.Apart && len(parts) == 0 {
		parts = append(parts, s.Save)
	}
	if len(s.Without) > 0 {
		parts = append(parts, perfWithoutName(perfModNames(s.Without, nil)))
	}
	return strings.Join(parts, " · ")
}

func perfCompareView(a *app.App, r *app.PerfReport, c *app.PerfComparison, names map[string]string) *PerfCompareView {
	v := &PerfCompareView{}
	for i, side := range []*PerfSideView{&v.A, &v.B} {
		*side = PerfSideView{Label: perfSideLabel(r, i), Facts: perfSideFacts(a, r.Sides[i]),
			Ran: slices.ContainsFunc(r.Runs, func(x app.PerfRun) bool { return x.Side == i })}
	}
	for _, s := range []struct{ speed, label string }{{app.PerfSpeed1, T("Speed 1")}, {app.PerfSpeed3, T("Speed 3")}} {
		if ch := c.Speed(s.speed); len(ch.A)+len(ch.B) > 0 {
			v.Speeds = append(v.Speeds, perfSpeedRow(s.label, ch))
		}
	}
	top := 0.0
	shown := c.Mods[:min(len(c.Mods), PerfPairsShown)]
	for _, m := range shown {
		top = max(top, m.A, m.B)
	}
	for _, m := range shown {
		v.Mods = append(v.Mods, perfModPair(m, names, top))
	}
	v.More = len(c.Mods) - len(shown)
	for _, e := range c.Errors {
		v.Errors = append(v.Errors, PerfErrorItem{Tag: perfTag(r.Kind, e.Side), Text: e.Message, Mods: strings.Join(e.Mods, ", "), Runs: Tf("%d of %d runs", e.Runs, e.Of)})
	}
	return v
}

func perfSpeedRow(label string, ch app.PerfChange) PerfSpeedRow {
	top := 0.0
	for _, x := range append(append([]float64{}, ch.A...), ch.B...) {
		top = max(top, x)
	}
	dots := func(tag string, vs []float64) []PerfDot {
		out := []PerfDot{}
		for _, x := range vs {
			d := PerfDot{Tip: joinFacts(tag, Tf("%s ticks/s", perfNum(x)))}
			if top > 0 {
				d.At = x / top
			}
			out = append(out, d)
		}
		return out
	}
	row := PerfSpeedRow{Label: label, A: dots("A", ch.A), B: dots("B", ch.B)}
	row.Result, row.Level = perfResult(ch)
	row.Tip = Tf("%s: A %s, B %s ticks per second", label, perfNums(ch.A), perfNums(ch.B))
	return row
}

func perfNums(vs []float64) string {
	if len(vs) == 0 {
		return "–"
	}
	out := make([]string, len(vs))
	for i, x := range vs {
		out[i] = perfNum(x)
	}
	return strings.Join(out, ", ")
}

func perfModName(id, name string, names map[string]string) string {
	if n := names[strings.ToLower(id)]; n != "" {
		return n
	}
	if name != "" {
		return name
	}
	return id
}

// perfMsTick is a time a tick, to a hundredth of a millisecond.
func perfMsTick(x float64) string { return fmtFloat(x, 2) }

func perfModPair(m app.PerfModChange, names map[string]string, top float64) PerfModPair {
	p := PerfModPair{ID: m.ID, Name: perfModName(m.ID, m.Name, names)}
	if top > 0 {
		p.FracA, p.FracB = m.A/top, m.B/top
	}
	d := m.B - m.A
	sign := "+"
	if d < 0 {
		sign = "−"
	}
	p.Delta = sign + perfMsTick(math.Abs(d))
	side := func(v float64, in bool) string {
		if !in {
			return T("not in the list")
		}
		return Tf("%s ms per tick", perfMsTick(v))
	}
	tip := []string{p.Name, "A " + side(m.A, m.InA), "B " + side(m.B, m.InB)}
	switch m.Verdict {
	case "up":
		p.Level = "bad"
	case "down":
		p.Level = "ok"
	case "unsure":
		tip = append(tip, T("Not enough runs"))
	default:
		tip = append(tip, T("No difference found"))
	}
	p.Tip = strings.Join(tip, "\n")
	return p
}

// perfRunsNote says how often the sides ran and what follows for the figures.
func perfRunsNote(c app.PerfChange, apart bool) string {
	n := Tf("A %d, B %d runs", len(c.A), len(c.B))
	switch c.Verdict {
	case "up", "down":
		n = joinFacts(n, T("the results do not overlap"))
	case "same":
		n = joinFacts(n, T("the results overlap or are less than 5% apart"))
	}
	if apart {
		n = joinFacts(n, T("the two ran at different times"))
	}
	return n
}

// perfSpeed3Finding is a comparison's first sentence.
func perfSpeed3Finding(s3 app.PerfChange, note string) PerfFinding {
	switch s3.Verdict {
	case "up":
		return PerfFinding{"ok", Tf("B is %s faster at speed 3", pctText(s3.Change)), note}
	case "down":
		return PerfFinding{"bad", Tf("B is %s slower at speed 3", pctText(-s3.Change)), note}
	case "same":
		return PerfFinding{"ok", T("No difference found at speed 3"), note}
	case "unsure":
		this := Tf("This time B was %s faster", pctText(s3.Change))
		if s3.Change < 0 {
			this = Tf("This time B was %s slower", pctText(-s3.Change))
		}
		return PerfFinding{"info", T("With one run on a side, a change cannot be told from noise"), joinFacts(this, note)}
	case "target":
		return PerfFinding{"info", T("The game aimed at another speed on each side, so the speeds do not compare"), Tf("A %s, B %s ticks/s", perfNums(s3.A), perfNums(s3.B))}
	}
	return PerfFinding{"warn", T("One side has no finished run, so there is nothing to compare"), ""}
}

func perfCompareFindings(r *app.PerfReport, c *app.PerfComparison, v *PerfCompareView, names map[string]string) []PerfFinding {
	var out []PerfFinding
	s3, s1 := c.Speed(app.PerfSpeed3), c.Speed(app.PerfSpeed1)
	note := perfRunsNote(s3, r.Apart)
	if c.Without != nil {
		out, v.Cost = perfWithoutFindings(c, names, note)
	}
	if len(out) == 0 {
		out = append(out, perfSpeed3Finding(s3, note))
	}
	switch s1.Verdict {
	case "up":
		out = append(out, PerfFinding{"ok", Tf("B is %s faster at speed 1", pctText(s1.Change)), ""})
	case "down":
		out = append(out, PerfFinding{"bad", Tf("B is %s slower at speed 1", pctText(-s1.Change)), ""})
	}
	first := func(side int) string { // the first of that side's errors
		for _, e := range v.Errors {
			if e.Tag == perfTag(r.Kind, side) {
				return joinFacts(e.Mods, e.Text)
			}
		}
		return ""
	}
	if n := c.NewErrors(1); n > 0 && c.Without != nil {
		out = append(out, PerfFinding{"info", Tf("%d error types only without it. The save may depend on it.", n), joinFacts(T("original save unchanged"), first(1))})
	} else if n > 0 {
		out = append(out, PerfFinding{"bad", Tf("Only B has %d kinds of error", n), first(1)})
	}
	if n := c.NewErrors(0); n > 0 {
		out = append(out, PerfFinding{"ok", Tf("Only A has %d kinds of error", n), first(0)})
	}
	for _, m := range c.Mods {
		if m.Verdict != "up" && m.Verdict != "down" || c.Without != nil && !m.InB { // left out on purpose: no finding
			continue
		}
		p := perfModPair(m, names, 0)
		f := PerfFinding{"warn", Tf("%s takes more time in B", p.Name), Tf("%s ms per tick", p.Delta)}
		if m.Verdict == "down" {
			f.Level, f.Text = "ok", Tf("%s takes less time in B", p.Name)
		}
		out = append(out, f)
		break
	}
	if f := perfDiffFinding(c.Diff); f.Text != "" && c.Without == nil {
		out = append(out, f)
	}
	return out
}

// perfDiffFinding says what the sides' lists differ in: their Mods, versions or order.
func perfDiffFinding(d app.PerfDiff) PerfFinding {
	var parts []string
	few := func(ms []app.PerfListMod) string {
		var n []string
		for i, m := range ms {
			if i == 3 {
				n = append(n, Tf("%d more", len(ms)-3))
				break
			}
			n = append(n, perfModName(m.ID, m.Name, nil))
		}
		return strings.Join(n, ", ")
	}
	if len(d.OnlyA) > 0 {
		parts = append(parts, "A +"+few(d.OnlyA))
	}
	if len(d.OnlyB) > 0 {
		parts = append(parts, "B +"+few(d.OnlyB))
	}
	n := len(d.OnlyA) + len(d.OnlyB) + len(d.Versions)
	if len(d.Versions) > 0 {
		var ms []app.PerfListMod
		for _, x := range d.Versions {
			ms = append(ms, x.B)
		}
		parts = append(parts, Tf("another version: %s", few(ms)))
	}
	if n > 0 {
		return PerfFinding{"info", Tf("The lists differ in %d Mods", n), strings.Join(parts, "; ")}
	}
	if d.Order {
		return PerfFinding{"info", T("The lists have the same Mods in another order"), ""}
	}
	return PerfFinding{}
}

// perfRunFindings: runs that failed or never came.
func perfRunFindings(r *app.PerfReport) []PerfFinding {
	var out []PerfFinding
	failed, why := 0, ""
	for _, run := range r.Runs {
		if run.Error != "" {
			if failed == 0 {
				why = Humanize(nil, run.Error)
			}
			failed++
		}
	}
	if failed > 0 {
		out = append(out, PerfFinding{"warn", Tf("%d runs failed", failed), why})
	}
	if n := r.Asked(); len(r.Runs) < n && !r.Apart {
		out = append(out, PerfFinding{"info", Tf("Stopped after %d of %d runs", len(r.Runs), n), ""})
	}
	return out
}

func perfRunMarks(a *app.App, r *app.PerfReport) []PerfRunMark {
	out := make([]PerfRunMark, 0, len(r.Runs))
	for _, run := range r.Runs {
		m := PerfRunMark{Side: run.Side, Tag: perfTag(r.Kind, run.Side), Failed: run.Perf == nil}
		if m.Tag == "" {
			m.Tag = perfNum(float64(run.Side + 1))
		}
		tip := []string{m.Tag + " · " + r.Sides[run.Side].Save, perfWhen(a, run.At)}
		if run.Perf == nil {
			tip = append(tip, Humanize(nil, run.Error))
		} else {
			for _, s := range run.Perf.Stages {
				if s.Speed == app.PerfSpeed3 {
					tip = append(tip, Tf("%s ticks/s", perfNum(s.TPS)))
				}
			}
		}
		m.Tip = strings.Join(tip, "\n")
		out = append(out, m)
	}
	return out
}

func perfGrowth(a *app.App, r *app.PerfReport) []PerfGrowthPoint {
	out := make([]PerfGrowthPoint, len(r.Sides))
	top := 0.0
	vals := make([][]float64, len(r.Sides))
	sum := app.PerfSideSpeeds(r, app.PerfSpeed3)
	for i := range r.Sides {
		vals[i] = sum[i].Runs
		for _, x := range vals[i] {
			top = max(top, x)
		}
	}
	for i, s := range r.Sides {
		p := PerfGrowthPoint{Label: s.Save, TPS: sum[i].Median}
		if !s.SavedAt.IsZero() {
			p.When = ShortDate(s.SavedAt)
		}
		if top > 0 {
			p.At = p.TPS / top
		}
		for _, x := range vals[i] {
			p.Runs = append(p.Runs, PerfDot{At: x / top, Tip: Tf("%s ticks/s", perfNum(x))})
		}
		p.Tip = joinFacts(s.Save, p.When, Tf("%s ticks/s", perfNums(vals[i])))
		out[i] = p
	}
	return out
}

func perfGrowthFindings(r *app.PerfReport, t app.PerfTrend) []PerfFinding {
	from, to := perfNum(t.From), perfNum(t.To)
	note := Tf("%d saves, the same list", len(r.Sides))
	switch t.Verdict {
	case "down":
		return []PerfFinding{{"warn", Tf("The save gets slower: from %s to %s ticks per second", from, to), note}}
	case "up":
		return []PerfFinding{{"ok", Tf("The save gets faster: from %s to %s ticks per second", from, to), note}}
	case "same":
		return []PerfFinding{{"ok", T("The speed does not change steadily from save to save"), joinFacts(Tf("From %s to %s ticks/s", from, to), note)}}
	case "unsure":
		return []PerfFinding{{"info", T("Too few runs to tell a trend from noise: take at least four saves, or run each twice"), joinFacts(Tf("From %s to %s ticks/s", from, to), note)}}
	}
	return []PerfFinding{{"warn", T("Fewer than two saves were measured"), ""}}
}

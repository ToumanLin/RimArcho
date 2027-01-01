package app

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
)

// Comparing performance reports (19 §10.1). One rule everywhere: something changed only when
// the two sides' runs do not overlap at all, and that takes at least two runs a side. One
// run a side shows figures and says that it cannot tell a change from noise.

// The sampled speeds a comparison looks at (logs.PerfStage.Speed).
const (
	PerfSpeed1 = "Normal"
	PerfSpeed3 = "Superfast"
)

// PerfChange is B against A in one figure.
type PerfChange struct {
	// Verdict: "up" or "down" (the runs do not overlap), "same" (they do, or differ by less
	// than matters), "unsure" (fewer than two runs on a side), "target" (the game aimed at
	// another speed on each side, so the figures do not compare), "" (a side has none).
	Verdict string
	// Change is B's median against A's: 0.1 is a tenth more.
	Change float64
	A, B   []float64
}

// The least difference worth a word, however still the runs are: a list against itself
// shows less than this.
const (
	perfLeastSpeed = 0.05 // of the speed
	perfLeastMs    = 0.05 // a Mod's ms per tick
	perfLeastMod   = 0.15 // of a Mod's own time
	perfTargetOff  = 0.10 // the sides' targets further apart than this do not compare
)

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(v))
	n := len(s) / 2
	if len(s)%2 == 1 {
		return s[n]
	}
	return (s[n-1] + s[n]) / 2
}

// span is what one run says about a figure: known exactly (lo == hi), or only that it is at
// most hi (a Mod under the record's costliest).
type span struct{ lo, hi float64 }

// apart is 1 when every one of b is above every one of a, -1 below, 0 when they overlap.
func apart(a, b []span) int {
	aLo, aHi, bLo, bHi := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, x := range a {
		aLo, aHi = min(aLo, x.lo), max(aHi, x.hi)
	}
	for _, x := range b {
		bLo, bHi = min(bLo, x.lo), max(bHi, x.hi)
	}
	switch {
	case bLo > aHi:
		return 1
	case bHi < aLo:
		return -1
	}
	return 0
}

// perfVerdict applies the rule. least and share: the smallest difference worth a word, in
// the figure's unit and as a share of the larger side.
func perfVerdict(a, b []span, least, share float64) string {
	if len(a) == 0 || len(b) == 0 {
		return ""
	}
	if len(a) < 2 || len(b) < 2 {
		return "unsure"
	}
	ma, mb := median(los(a)), median(los(b))
	d := math.Abs(mb - ma)
	if d < least || d < share*max(ma, mb) {
		return "same"
	}
	switch apart(a, b) {
	case 1:
		return "up"
	case -1:
		return "down"
	}
	return "same"
}

func los(s []span) []float64 {
	out := make([]float64, len(s))
	for i, x := range s {
		out[i] = x.lo
	}
	return out
}

func spans(v []float64) []span {
	out := make([]span, len(v))
	for i, x := range v {
		out[i] = span{x, x}
	}
	return out
}

func changeOf(a, b []float64) float64 {
	ma, mb := median(a), median(b)
	if ma <= 0 {
		return 0
	}
	return mb/ma - 1
}

// speeds are side's ticks per second at a sampled speed, one per run that measured it.
func (r *PerfReport) speeds(side int, speed string) []float64 {
	return r.stage(side, speed, func(tps, _ float64) float64 { return tps })
}

func (r *PerfReport) stage(side int, speed string, f func(tps, target float64) float64) []float64 {
	var out []float64
	for _, run := range r.Runs {
		if run.Side != side || run.Perf == nil {
			continue
		}
		for _, s := range run.Perf.Stages {
			if s.Speed == speed {
				out = append(out, f(s.TPS, s.Target))
				break
			}
		}
	}
	return out
}

// PerfComparison is side B of a report against side A.
type PerfComparison struct {
	Speeds map[string]PerfChange
	Mods   []PerfModChange
	Errors []PerfErrorDiff
	Diff   PerfDiff
	// RunsA and RunsB measured something.
	RunsA, RunsB int
	// Deep: both sides timed the Mods.
	Deep bool
	// Without: B is A's list without some Mods, and what that came to; nil otherwise.
	Without *PerfWithoutResult
}

// Speed is the change at one sampled speed.
func (c *PerfComparison) Speed(speed string) PerfChange { return c.Speeds[speed] }

// NewErrors counts the kinds of error that side (0 A, 1 B) had in every run and the other in
// none.
func (c *PerfComparison) NewErrors(side int) (n int) {
	for _, e := range c.Errors {
		if e.Side == side && e.Runs == e.Of {
			n++
		}
	}
	return n
}

// PerfModChange is one Mod's main-thread time per tick at speed 3 on each side: the medians
// in ms, and the verdict of the rule.
type PerfModChange struct {
	ID, Name string
	A, B     float64
	// InA and InB: the side's list has the Mod.
	InA, InB bool
	Verdict  string
}

// PerfErrorDiff is a kind of error only one side had: in Runs of its Of runs.
type PerfErrorDiff struct {
	Side     int
	Runs, Of int
	PerfError
}

// PerfDiff is what the two sides differ in.
type PerfDiff struct {
	Save, Config, Game bool
	OnlyA, OnlyB       []PerfListMod
	Versions           []PerfVersionDiff
	Order              bool // the same Mods in another order
	// Unknown: a side's list was not recorded (a result from before reports).
	Unknown bool
}

// PerfVersionDiff is a Mod both sides have in another version.
type PerfVersionDiff struct{ A, B PerfListMod }

// Same: nothing recorded differs.
func (d PerfDiff) Same() bool {
	return !d.Save && !d.Config && !d.Game && !d.Order && !d.Unknown && len(d.OnlyA)+len(d.OnlyB)+len(d.Versions) == 0
}

// ComparePerf compares side B of a comparison with side A.
func ComparePerf(r *PerfReport) *PerfComparison {
	c := &PerfComparison{Speeds: map[string]PerfChange{}}
	if len(r.Sides) != 2 {
		return c
	}
	for _, run := range r.Runs {
		if run.Perf == nil {
			continue
		}
		if run.Side == 0 {
			c.RunsA++
		} else {
			c.RunsB++
		}
	}
	target := func(_, target float64) float64 { return target }
	for _, speed := range []string{PerfSpeed1, PerfSpeed3} {
		a, b := r.speeds(0, speed), r.speeds(1, speed)
		ch := PerfChange{A: a, B: b, Change: changeOf(a, b), Verdict: perfVerdict(spans(a), spans(b), 0, perfLeastSpeed)}
		ta, tb := median(r.stage(0, speed, target)), median(r.stage(1, speed, target))
		if ch.Verdict != "" && ta > 0 && tb > 0 && math.Abs(tb-ta) > perfTargetOff*max(ta, tb) {
			ch.Verdict = "target"
		}
		c.Speeds[speed] = ch
	}
	c.Diff = diffSides(r.Sides[0], r.Sides[1])
	c.Mods, c.Deep = r.modChanges()
	c.Errors = r.errorDiffs()
	c.Without = r.withoutResult(c)
	return c
}

// modCosts are the Mods' ms per tick at speed 3 in one run, and the least of a Mod the
// record lists: one it leaves out took no more. ok is false without method timing.
func (run *PerfRun) modCosts() (ms map[string]float64, floor float64, ok bool) {
	if run.Perf == nil || run.Perf.Cost == nil || run.Perf.Cost.TotalMs <= 0 {
		return nil, 0, false
	}
	tps, work := 0.0, 1.0
	for _, s := range run.Perf.Stages {
		if s.Speed == PerfSpeed3 {
			tps = s.TPS
			if s.Seconds > 0 { // the stages sample equally long; a game at its full speed idles part of it
				work = min(1, run.Perf.Cost.TotalMs/(s.Seconds*1000))
			}
		}
	}
	if tps <= 0 {
		return nil, 0, false
	}
	ms = map[string]float64{}
	floor = math.Inf(1)
	for _, m := range run.Perf.Cost.Mods {
		// the deep stages run at speed 3: a share of a second's work over its ticks
		v := m.Share * work * 1000 / tps
		ms[normPkg(m.ID)] = v
		floor = min(floor, v)
	}
	if run.Perf.Cost.ModCount <= len(run.Perf.Cost.Mods) || math.IsInf(floor, 1) {
		floor = 0 // every timed Mod is listed
	}
	return ms, floor, true
}

func (r *PerfReport) modChanges() ([]PerfModChange, bool) {
	type runCost struct {
		ms    map[string]float64
		floor float64
	}
	var costs [2][]runCost
	ids := map[string]bool{}
	for i := range r.Runs {
		run := &r.Runs[i]
		ms, floor, ok := run.modCosts()
		if !ok {
			continue
		}
		costs[run.Side] = append(costs[run.Side], runCost{ms, floor})
		for id := range ms {
			ids[id] = true
		}
	}
	if len(costs[0]) == 0 || len(costs[1]) == 0 {
		return nil, false
	}
	var lists [2]map[string]string
	for s := range lists {
		lists[s] = map[string]string{}
		for _, m := range r.Sides[s].Mods {
			lists[s][normPkg(m.ID)] = m.Name
		}
	}
	var out []PerfModChange
	for id := range ids {
		m := PerfModChange{ID: id}
		var side [2][]span
		in := [2]bool{}
		for s := range side {
			name, has := lists[s][id]
			if m.Name == "" {
				m.Name = name
			}
			in[s] = has
			for _, c := range costs[s] {
				v, listed := c.ms[id]
				switch {
				case listed:
					in[s] = true
					side[s] = append(side[s], span{v, v})
				case has || len(lists[s]) == 0:
					side[s] = append(side[s], span{0, c.floor})
				default: // not in this side's list: it takes nothing
					side[s] = append(side[s], span{0, 0})
				}
			}
		}
		m.InA, m.InB = in[0], in[1]
		m.A, m.B = median(los(side[0])), median(los(side[1]))
		m.Verdict = perfVerdict(side[0], side[1], perfLeastMs, perfLeastMod)
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		di, dj := math.Abs(out[i].B-out[i].A), math.Abs(out[j].B-out[j].A)
		if di != dj {
			return di > dj
		}
		return out[i].ID < out[j].ID
	})
	return out, true
}

func (r *PerfReport) errorDiffs() []PerfErrorDiff {
	var of [2]int
	var all [2]map[string]bool
	all[0], all[1] = map[string]bool{}, map[string]bool{}
	type hit struct {
		runs int
		e    PerfError
	}
	var hits [2]map[string]*hit
	hits[0], hits[1] = map[string]*hit{}, map[string]*hit{}
	var order [2][]string
	for _, run := range r.Runs {
		if run.Perf == nil { // it stopped early: what it lacks says nothing
			continue
		}
		s := run.Side
		of[s]++
		for _, k := range run.ErrorKeys {
			all[s][k] = true
		}
		for _, e := range run.Errors {
			all[s][e.Key] = true
			h := hits[s][e.Key]
			if h == nil {
				h = &hit{e: e}
				hits[s][e.Key] = h
				order[s] = append(order[s], e.Key)
			}
			h.runs++
		}
	}
	var out []PerfErrorDiff
	if of[0] == 0 || of[1] == 0 {
		return nil
	}
	for _, s := range []int{1, 0} {
		for _, k := range order[s] {
			if h := hits[s][k]; !all[1-s][k] {
				out = append(out, PerfErrorDiff{Side: s, Runs: h.runs, Of: of[s], PerfError: h.e})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { // in every run first
		return (out[i].Runs == out[i].Of) && (out[j].Runs != out[j].Of)
	})
	return out
}

func diffSides(a, b PerfSide) PerfDiff {
	d := PerfDiff{Save: a.Save != b.Save || !a.SavedAt.Equal(b.SavedAt) || a.SaveSize != b.SaveSize,
		Config: a.Env != b.Env, Game: a.GameVersion != b.GameVersion}
	if len(a.Mods) == 0 || len(b.Mods) == 0 {
		d.Unknown = true
		return d
	}
	byID := func(ms []PerfListMod) map[string]PerfListMod {
		out := map[string]PerfListMod{}
		for _, m := range ms {
			out[normPkg(m.ID)] = m
		}
		return out
	}
	ma, mb := byID(a.Mods), byID(b.Mods)
	var oa, ob []string
	for _, m := range a.Mods {
		other, ok := mb[normPkg(m.ID)]
		if !ok {
			d.OnlyA = append(d.OnlyA, m)
			continue
		}
		oa = append(oa, normPkg(m.ID))
		if m.Version != other.Version || m.Updated != 0 && other.Updated != 0 && m.Updated != other.Updated {
			d.Versions = append(d.Versions, PerfVersionDiff{m, other})
		}
	}
	for _, m := range b.Mods {
		if _, ok := ma[normPkg(m.ID)]; !ok {
			d.OnlyB = append(d.OnlyB, m)
			continue
		}
		ob = append(ob, normPkg(m.ID))
	}
	d.Order = !slices.Equal(oa, ob)
	return d
}

// JoinPerf puts two kept reports side by side as a comparison that is not itself kept. A
// report with several sides has to say which (PerfReport's ":a").
func JoinPerf(x, y *PerfReport) (*PerfReport, error) {
	for _, r := range []*PerfReport{x, y} {
		if len(r.Sides) != 1 {
			return nil, fmt.Errorf("%s has %d sides: name one of them, as %s:a", r.Title(), len(r.Sides), r.ID)
		}
	}
	r := &PerfReport{Format: PerfFormat, Kind: PerfCompare, At: x.At, Apart: true, Deep: x.Deep && y.Deep,
		Times: max(len(x.Runs), len(y.Runs)), Sides: []PerfSide{x.Sides[0], y.Sides[0]}}
	if x.Name != "" || y.Name != "" {
		r.Name = strings.Join([]string{x.Title(), y.Title()}, " / ")
	}
	for s, from := range []*PerfReport{x, y} {
		for _, run := range from.Runs {
			run.Side = s
			r.Runs = append(r.Runs, run)
		}
	}
	return r, nil
}

// PerfTrend is how the speed went over a colony's saves.
type PerfTrend struct {
	// Verdict: "down", "up", "same" (no steady direction), "unsure" (too few saves or runs).
	Verdict  string
	From, To float64 // the first and the last save's median ticks per second
}

// perfSteady is how many more of the saves' pairs must go one way than the other, as a
// share: with five saves one pair may go against it, which chance does 1 time in 24.
const perfSteady = 0.8

// TrendPerf reads a growth report at speed 3. With two runs a save the first and the last
// save are compared by the rule; with one run each, at least four saves must go steadily
// one way.
func TrendPerf(r *PerfReport) PerfTrend {
	var meds []float64
	var runs [][]float64
	twice := true
	for i := range r.Sides {
		v := r.speeds(i, PerfSpeed3)
		if len(v) == 0 {
			continue
		}
		twice = twice && len(v) >= 2
		meds, runs = append(meds, median(v)), append(runs, v)
	}
	if len(meds) < 2 {
		return PerfTrend{}
	}
	t := PerfTrend{From: meds[0], To: meds[len(meds)-1]}
	if twice {
		t.Verdict = perfVerdict(spans(runs[0]), spans(runs[len(runs)-1]), 0, perfLeastSpeed)
		return t
	}
	if len(meds) < 4 {
		t.Verdict = "unsure"
		return t
	}
	pairs, way := 0, 0
	for i := range meds {
		for j := i + 1; j < len(meds); j++ {
			pairs++
			switch {
			case meds[j] > meds[i]:
				way++
			case meds[j] < meds[i]:
				way--
			}
		}
	}
	t.Verdict = "same"
	steady := float64(way) / float64(pairs)
	if math.Abs(t.To-t.From) >= 2*perfLeastSpeed*max(t.To, t.From) {
		if steady >= perfSteady {
			t.Verdict = "up"
		} else if steady <= -perfSteady {
			t.Verdict = "down"
		}
	}
	return t
}

// PerfSpeeds are one side's ticks per second at a speed.
type PerfSpeeds struct {
	Runs   []float64
	Median float64
}

// PerfSideSpeeds are every side's speeds, in order.
func PerfSideSpeeds(r *PerfReport, speed string) []PerfSpeeds {
	out := make([]PerfSpeeds, len(r.Sides))
	for i := range r.Sides {
		v := r.speeds(i, speed)
		out[i] = PerfSpeeds{v, median(v)}
	}
	return out
}

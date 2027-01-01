package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

// PerfSpec is what a report is to measure: the settings of the page's setup. They can be
// kept under a name (PerfSetups).
type PerfSpec struct {
	Kind string `json:"kind"`
	// A is the one side of a single run, side A of a comparison, and the list and Game
	// Config of a growth report (its saves are in Saves).
	A PerfSideSpec `json:"a"`
	// B: what side B has different; an empty field is A's.
	B     PerfSideSpec `json:"b,omitzero"`
	Saves []string     `json:"saves,omitempty"`
	Times int          `json:"times,omitempty"` // runs a side (default 1)
	Deep  bool         `json:"deep,omitempty"`
	Name  string       `json:"name,omitempty"` // the report's
}

// PerfSideSpec names a side: a Game Config, a plan and a save ("" the current ones; a save
// must be named).
type PerfSideSpec struct {
	Env  string `json:"env,omitempty"`
	Plan string `json:"plan,omitempty"`
	Save string `json:"save,omitempty"`
	// Without are packageIds of the plan's Mods this side runs without; Mods that need one of
	// them go too, except those in Keep.
	Without []string `json:"without,omitempty"`
	Keep    []string `json:"keep,omitempty"`
}

// IsZero: the side names nothing.
func (s PerfSideSpec) IsZero() bool {
	return s.Env == "" && s.Plan == "" && s.Save == "" && len(s.Without)+len(s.Keep) == 0
}

// PerfTimes are the choices of runs a side; more only takes longer.
var PerfTimes = []int{1, 3, 5}

const (
	perfMaxTimes = 20
	perfMaxSaves = 20
)

// sides are the sides the spec names, in order.
func (s PerfSpec) sides() ([]PerfSideSpec, error) {
	if s.Times < 0 || s.Times > perfMaxTimes {
		return nil, fmt.Errorf("a side runs 1 to %d times", perfMaxTimes)
	}
	or := func(v, d string) string {
		if v == "" {
			return d
		}
		return v
	}
	switch s.Kind {
	case PerfSingle, "":
		return []PerfSideSpec{s.A}, nil
	case PerfCompare:
		b := PerfSideSpec{Env: or(s.B.Env, s.A.Env), Plan: s.B.Plan, Save: or(s.B.Save, s.A.Save), Without: s.B.Without, Keep: s.B.Keep}
		if b.Plan == "" && strings.EqualFold(b.Env, s.A.Env) {
			b.Plan = s.A.Plan // another Game Config has lists of its own: its current one
		}
		return []PerfSideSpec{s.A, b}, nil
	case PerfGrowth:
		if len(s.Saves) < 2 || len(s.Saves) > perfMaxSaves {
			return nil, fmt.Errorf("name 2 to %d saves of one colony", perfMaxSaves)
		}
		var out []PerfSideSpec
		for _, save := range s.Saves {
			out = append(out, PerfSideSpec{Env: s.A.Env, Plan: s.A.Plan, Save: save})
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown kind of report %q", s.Kind)
}

// PerfOrder is the order the sides run in: forward, then back, then forward (A B B A A B), so
// that a computer that warms up or slows down costs every side about the same.
func PerfOrder(sides, times int) []int {
	out := make([]int, 0, sides*times)
	for t := 0; t < times; t++ {
		for i := 0; i < sides; i++ {
			if t%2 == 0 {
				out = append(out, i)
			} else {
				out = append(out, sides-1-i)
			}
		}
	}
	return out
}

// PerfEvent is a report's progress: a run begins (State "start"), moves on ("step"), has its
// result ("done") or failed ("failed").
type PerfEvent struct {
	State string  `json:"state"`
	Run   int     `json:"run"` // from 0
	Of    int     `json:"of"`
	Side  int     `json:"side"`
	Step  LagStep `json:"step,omitempty"`
	TPS   float64 `json:"tps,omitempty"` // speed 3's ticks per second
	// Errors: the kinds of error the run's log had.
	Errors int    `json:"errors,omitempty"`
	Error  string `json:"error,omitempty"`
	ID     string `json:"id,omitempty"` // the report, once it is kept
}

const perfEventPrefix = "progress: perf "

// PerfEventLine is the progress line `archo perf run` prints for e; ChildPerf reads it.
func PerfEventLine(e PerfEvent) string {
	b, _ := json.Marshal(e)
	return perfEventPrefix + string(b)
}

// PerfHooks hear a report being made.
type PerfHooks struct {
	Progress func(string) // the test runs' own lines
	Event    func(PerfEvent)
	Timeout  time.Duration // each run's limit (0: the analysis's own)
}

// perfSideNow is a side ready to run: what the report says of it, and what the analysis is
// given.
type perfSideNow struct {
	PerfSide
	plan, save string
	without    []string // everything left out of plan
}

// spec names the side again, to see whether it is still the same.
func (n *perfSideNow) spec() PerfSideSpec {
	s := PerfSideSpec{Env: n.Env, Plan: n.plan, Save: n.save, Keep: n.Keep}
	for _, m := range n.Without {
		s.Without = append(s.Without, m.ID)
	}
	return s
}

// perfSide reads a side as it is now and refuses one that cannot run: no profiler in its
// game, no such list or save, no Archo Monitor in the list, a save the list has not all Mods for.
func (a *App) perfSide(s PerfSideSpec) (*perfSideNow, error) {
	if strings.TrimSpace(s.Save) == "" {
		return nil, errors.New("the lag analysis needs a save: give its name, saves reference or .rws path")
	}
	prev := a.EnvName
	if s.Env != "" {
		a.EnvName = s.Env
		defer func() { a.EnvName = prev }()
	}
	e, err := a.Env()
	if err != nil {
		return nil, err
	}
	if ok, why := LagSupported(e.GameVersion); !ok {
		return nil, errors.New(why)
	}
	st, err := a.testRunPlan(s.Plan)
	if err != nil {
		return nil, err
	}
	whole := st
	if st, err = a.perfWithout(st, s); err != nil {
		return nil, err
	}
	if err := lagNeedsMonitor(st); err != nil {
		return nil, err
	}
	var out []string
	for id := range st.leftOut {
		out = append(out, id)
	}
	slices.Sort(out)
	save, err := a.testRunSave(st, s.Save, out...)
	if err != nil {
		return nil, err
	}
	n := &perfSideNow{without: out, plan: PlanRef(st.Plan), save: save.Path, PerfSide: PerfSide{Save: perfSaveName(save.Name), Plan: st.Plan.Name,
		Env: e.Name, EnvID: e.ID, GameVersion: e.GameVersion, Mods: a.perfList(st)}}
	n.Keep = s.Keep
	for _, m := range a.perfList(whole) {
		if slices.ContainsFunc(s.Without, func(id string) bool { return normPkg(id) == normPkg(m.ID) }) {
			n.Without = append(n.Without, m)
		}
	}
	if fi, err := os.Stat(save.Path); err == nil {
		n.SavedAt, n.SaveSize = fi.ModTime().UTC().Truncate(time.Second), fi.Size()
	}
	return n, nil
}

// perfList is st's list with each Mod's name and version.
func (a *App) perfList(st *LoadoutState) []PerfListMod {
	out := make([]PerfListMod, 0, len(st.List))
	vers := a.modVersions(st.Ix.Mods, "")
	for _, e := range st.List {
		m := st.Ix.ByID[e.Instance]
		if m == nil {
			out = append(out, PerfListMod{ID: e.Missing})
			continue
		}
		out = append(out, PerfListMod{ID: m.PackageID, Name: m.DisplayName(), Version: vers[m.SnapID], Updated: m.ACFTimeUpdated})
	}
	return out
}

// RunPerf measures spec, run by run, and keeps the report: it is written after every run that
// measured something, so a stop, a crash or a later failure loses none. A failed run is in
// the report with its reason. The error is set when nothing was measured.
func (a *App) RunPerf(ctx context.Context, spec PerfSpec, h PerfHooks) (*PerfReport, error) {
	specs, err := spec.sides()
	if err != nil {
		return nil, err
	}
	name, err := perfName(spec.Name)
	if err != nil {
		return nil, err
	}
	rep := &PerfReport{Format: PerfFormat, Kind: spec.Kind, Name: name, Times: max(1, spec.Times), Deep: spec.Deep}
	if rep.Kind == "" {
		rep.Kind = PerfSingle
	}
	var now []*perfSideNow
	for i, s := range specs {
		if i > 0 && s.Save == specs[0].Save {
			s.Save = now[0].save // the same file, whatever another Game Config calls by its name
		}
		n, err := a.perfSide(s)
		if err != nil {
			switch rep.Kind {
			case PerfCompare:
				err = fmt.Errorf("side %s: %w", string(rune('A'+i)), err)
			case PerfGrowth:
				err = fmt.Errorf("%s: %w", s.Save, err)
			}
			return nil, err
		}
		now = append(now, n)
	}
	if rep.Kind == PerfGrowth {
		slices.SortStableFunc(now, func(x, y *perfSideNow) int { return x.SavedAt.Compare(y.SavedAt) })
	}
	for _, n := range now {
		rep.Sides = append(rep.Sides, n.PerfSide)
	}
	return rep, a.runPerfSides(ctx, rep, now, h)
}

func (a *App) runPerfSides(ctx context.Context, rep *PerfReport, now []*perfSideNow, h PerfHooks) error {
	tell := h.Event
	if tell == nil {
		tell = func(PerfEvent) {}
	}
	order := PerfOrder(len(now), rep.Times)
	rep.At = a.Now()
	var failed []error
	for i, side := range order {
		if ctx.Err() != nil {
			break
		}
		ev := PerfEvent{State: "start", Run: i, Of: len(order), Side: side, ID: rep.ID}
		tell(ev)
		at := a.Now()
		res, err := a.runPerfSide(ctx, now[side], rep, h, func(s LagStep) {
			step := ev
			step.State, step.Step = "step", s
			tell(step)
		})
		if err == nil && len(order) > 1 && speed3(res) == 0 { // nothing to compare; alone it is shown as it is
			err = fmt.Errorf("Archo Monitor stopped before speed 3 was measured (%s)", cmp.Or(res.Perf.Reason, "no reason given"))
		}
		if err != nil && ctx.Err() != nil {
			break // stopped in the middle of this run: it measured nothing
		}
		if err != nil {
			failed = append(failed, err)
			rep.Runs = append(rep.Runs, PerfRun{Side: side, At: at, Error: firstLine(err.Error())})
			ev.State, ev.Error = "failed", firstLine(err.Error())
		} else {
			run := lagRun(res, side)
			run.At = at
			rep.Runs = append(rep.Runs, run)
			ev.State, ev.TPS, ev.Errors = "done", speed3(res), len(res.ErrorKeys)
		}
		if rep.OK() > 0 {
			if err := a.keepPerf(rep); err != nil {
				return err
			}
			ev.ID = rep.ID
		}
		tell(ev)
	}
	switch {
	case rep.OK() > 0:
		return nil
	case len(failed) > 0:
		return failed[0]
	}
	return ctx.Err()
}

func speed3(l *LagResult) float64 {
	for _, s := range l.Perf.Stages {
		if s.Speed == PerfSpeed3 {
			return s.TPS
		}
	}
	return 0
}

// runPerfSide runs one side once. A list edited since the report began is not the side any
// more: its run is refused rather than mixed in.
func (a *App) runPerfSide(ctx context.Context, n *perfSideNow, rep *PerfReport, h PerfHooks, step func(LagStep)) (*LagResult, error) {
	if len(rep.Runs) > 0 {
		cur, err := a.perfSide(n.spec())
		if err != nil {
			return nil, err
		}
		if d := diffSides(n.PerfSide, cur.PerfSide); !d.Same() {
			return nil, errors.New("the list, its Mods or the save changed after the first run, so this run would compare something else")
		}
	}
	run := a.LagRunner
	if run == nil {
		run = a.analyzeLag
	}
	return run(ctx, LagOptions{Env: n.Env, Plan: n.plan, Save: n.save, Without: n.without, Deep: rep.Deep, Timeout: h.Timeout, Progress: h.Progress, Step: step})
}

// EstimatePerf is how long spec should take, from the Game Configs' earlier test runs; 0 when
// one of them has none to go by. Runs is how often the game starts.
func (a *App) EstimatePerf(spec PerfSpec) (total time.Duration, runs int, err error) {
	sides, err := spec.sides()
	if err != nil {
		return 0, 0, err
	}
	times := max(1, spec.Times)
	known := true
	for _, s := range sides {
		id, err := a.envIDOf(s.Env)
		if err != nil {
			return 0, 0, err
		}
		e := a.EstimateLagOf(id, spec.Deep)
		known = known && e.Total > 0
		total += e.Total * time.Duration(times)
	}
	if !known {
		total = 0
	}
	return total, len(sides) * times, nil
}

func (a *App) envIDOf(name string) (string, error) {
	prev := a.EnvName
	if name != "" {
		a.EnvName = name
		defer func() { a.EnvName = prev }()
	}
	e, err := a.Env()
	if err != nil {
		return "", err
	}
	return e.ID, nil
}

// perfErrorLimit is how many kinds of error a run keeps with their message.
const perfErrorLimit = 30

// perfErrors are a test run's kinds of error for the report.
func (a *App) perfErrors(r *TestRunReport) (errs []PerfError, keys []string) {
	clean := a.perfRedactor()
	hash := func(key string) string {
		sum := sha256.Sum256([]byte(key))
		return hex.EncodeToString(sum[:6])
	}
	for _, k := range r.clusterKeys {
		keys = append(keys, hash(k))
	}
	for i, c := range r.Clusters {
		if i == perfErrorLimit {
			break
		}
		e := PerfError{Key: hash(c.key), Class: c.Class, Message: clean(shortMessage(c.Message)), Count: c.Count, Mods: c.Mods}
		errs = append(errs, e)
	}
	return errs, keys
}

// ChildPerf runs `archo perf run` for spec in a hidden child process, as the window runs
// its other long jobs, and passes on its events. The child, and the game it starts (tied to it,
// 20 §2), end with ctx and with this process however it ends. A stop asks the child to end, so the runs it finished are kept.
func ChildPerf(ctx context.Context, exe, home string, spec PerfSpec, event func(PerfEvent)) error {
	return childStepsStop(ctx, exe, home, PerfArgv(spec), perfLine(event), true)
}

// perfLine reads one output line of that child: an event goes to event, and it says whether
// the line was progress.
func perfLine(event func(PerfEvent)) func(string) bool {
	return func(l string) bool {
		rest, ok := strings.CutPrefix(l, perfEventPrefix)
		var e PerfEvent
		if ok && event != nil && json.Unmarshal([]byte(rest), &e) == nil {
			event(e)
		}
		return ok || strings.HasPrefix(l, LagStepLine(""))
	}
}

// PerfArgv is the command line of spec, for the window's child and for the player to copy.
// Values go as --flag=value and the saves last, behind "--", so none is read as a flag.
func PerfArgv(s PerfSpec) []string {
	args := []string{"perf", "run"}
	str := func(flag, v string) {
		if v != "" {
			args = append(args, "--"+flag+"="+v)
		}
	}
	str("env", s.A.Env)
	str("plan", s.A.Plan)
	if s.Kind == PerfCompare {
		args = append(args, "--compare")
		str("env-b", s.B.Env)
		str("plan-b", s.B.Plan)
		str("save-b", s.B.Save)
		for _, id := range s.B.Without {
			str("without", id)
		}
		for _, id := range s.B.Keep {
			str("keep", id)
		}
	}
	if s.Times > 1 {
		str("times", fmt.Sprint(s.Times))
	}
	if s.Deep {
		args = append(args, "--deep")
	}
	str("name", s.Name)
	if s.Kind == PerfGrowth {
		return append(append(args, "--"), s.Saves...)
	}
	return append(args, "--", s.A.Save)
}

// perfSetupsMeta keeps the settings the player saved under a name.
const perfSetupsMeta = "perf-setups"

// PerfSetup is a setup saved under a name.
type PerfSetup struct {
	Name string   `json:"name"`
	Spec PerfSpec `json:"spec"`
}

// PerfSetups are the saved setups, by name.
func (a *App) PerfSetups() []PerfSetup {
	var out []PerfSetup
	_ = json.Unmarshal([]byte(a.Store.Meta(perfSetupsMeta)), &out)
	return out
}

// SavePerfSetup saves spec under name, over one of that name.
func (a *App) SavePerfSetup(name string, spec PerfSpec) error {
	name, err := perfName(name)
	if err != nil {
		return err
	}
	if name == "" {
		return errors.New("saved settings need a name")
	}
	if _, err := spec.sides(); err != nil {
		return err
	}
	spec.Name = ""
	return a.changePerfSetups(func(l []PerfSetup) []PerfSetup {
		return append(l, PerfSetup{name, spec})
	}, name)
}

// DeletePerfSetup forgets the setup saved under name.
func (a *App) DeletePerfSetup(name string) error {
	return a.changePerfSetups(func(l []PerfSetup) []PerfSetup { return l }, name)
}

// changePerfSetups applies f to the setups without the one called name, and sorts them.
func (a *App) changePerfSetups(f func([]PerfSetup) []PerfSetup, name string) error {
	return a.Store.UpdateMeta(perfSetupsMeta, func(old string) (string, error) {
		var l []PerfSetup
		_ = json.Unmarshal([]byte(old), &l)
		l = f(slices.DeleteFunc(l, func(s PerfSetup) bool { return strings.EqualFold(s.Name, name) }))
		slices.SortFunc(l, func(x, y PerfSetup) int { return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
		b, err := json.Marshal(l)
		return string(b), err
	})
}

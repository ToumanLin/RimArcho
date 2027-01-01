package view

import (
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// The page's setup and a running report (16 §2.4.1, 19 §10.1).

// PerfSetup is what a run can be set up with.
type PerfSetup struct {
	// Why there is nothing to run: no Game Config of a game with the profiler, or no save yet.
	Why   string          `json:"why,omitempty"`
	Envs  []PerfEnvChoice `json:"envs"`
	Plans []PerfChoice    `json:"plans"`
	// Saves are every save a Game Config here can load, newest first.
	Saves []PerfSaveChoice `json:"saves"`
	Saved []app.PerfSetup  `json:"saved,omitempty"`
	Times []int            `json:"times"`
	// Start is the setup the page opens with: the current Game Config, its list and newest save.
	Start app.PerfSpec `json:"start"`
	Keep  string       `json:"keep"`
}

// PerfChoice is one option: Ref as the spec takes it, Name and Note as the player reads it.
type PerfChoice struct {
	Ref  string `json:"ref"`
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

// PerfEnvChoice is a Game Config and the list it has on now.
type PerfEnvChoice struct {
	PerfChoice
	Plan string `json:"plan"`
}

// PerfSaveChoice is a save, its colony, and the Game Configs whose folder has it.
type PerfSaveChoice struct {
	PerfChoice
	Colony string   `json:"colony"`
	Key    string   `json:"key"` // the colony's
	Envs   []string `json:"envs"`
}

// PerfSetupOf is the setup page for a; saves is the listing of every save.
func PerfSetupOf(a *app.App, saves *app.SaveList) (*PerfSetup, error) {
	s := &PerfSetup{Envs: []PerfEnvChoice{}, Plans: []PerfChoice{}, Saves: []PerfSaveChoice{}, Saved: a.PerfSetups(), Times: app.PerfTimes, Keep: PerfKeepText()}
	envs, err := a.Store.Envs()
	if err != nil {
		return nil, err
	}
	cur, err := a.Env()
	if err != nil {
		return nil, err
	}
	for _, e := range envs {
		if ok, _ := app.LagSupported(e.GameVersion); !ok {
			continue
		}
		plans, err := a.PlansIn(e.ID)
		if err != nil {
			return nil, err
		}
		c := PerfEnvChoice{PerfChoice: PerfChoice{Ref: e.Name, Name: e.Name, Note: e.GameVersion}}
		for _, p := range plans {
			if p.Current {
				c.Plan = app.PlanRef(p.Plan)
			}
			if len(s.Envs) == 0 { // the lists are the same for every Game Config
				s.Plans = append(s.Plans, PerfChoice{Ref: app.PlanRef(p.Plan), Name: p.Plan.Name, Note: Plural(p.Entries, "Mod")})
			}
		}
		s.Envs = append(s.Envs, c)
	}
	if len(s.Envs) == 0 {
		s.Why = T("Needs RimWorld 1.7: older versions have no built-in profiler")
		return s, nil
	}
	s.addSaves(a, saves)
	s.start(cur.Name)
	return s, nil
}

func (s *PerfSetup) addSaves(a *app.App, l *app.SaveList) {
	type timed struct {
		PerfSaveChoice
		at time.Time
	}
	var all []timed
	for _, c := range l.Colonies {
		for _, sv := range c.Saves {
			if sv.Folder == nil || sv.Folder.Pack != "" {
				continue
			}
			x := timed{PerfSaveChoice{PerfChoice: PerfChoice{Ref: sv.Path, Name: sv.Name, Note: joinFacts(perfWhen(a, sv.ModTime), SizeText(sv.Size))}, Colony: c.Name, Key: c.Key}, sv.ModTime}
			for _, e := range sv.Folder.Envs {
				if slices.ContainsFunc(s.Envs, func(v PerfEnvChoice) bool { return v.Ref == e.Name }) {
					x.Envs = append(x.Envs, e.Name)
				}
			}
			if len(x.Envs) > 0 {
				all = append(all, x)
			}
		}
	}
	slices.SortStableFunc(all, func(x, y timed) int { return y.at.Compare(x.at) })
	for _, x := range all {
		s.Saves = append(s.Saves, x.PerfSaveChoice)
	}
}

func (s *PerfSetup) start(cur string) {
	e := s.Envs[0]
	for _, x := range s.Envs {
		if x.Ref == cur {
			e = x
		}
	}
	s.Start = app.PerfSpec{Kind: app.PerfSingle, A: app.PerfSideSpec{Env: e.Ref, Plan: e.Plan}, Times: 3, Deep: true}
	for _, sv := range s.Saves {
		if slices.Contains(sv.Envs, e.Ref) {
			s.Start.A.Save = sv.Ref
			break
		}
	}
	if s.Start.A.Save == "" {
		s.Why = T("No save yet")
	}
}

// PerfTime is how long a setup takes: Text in large, Note under it.
type PerfTime struct {
	Text string `json:"text"`
	Note string `json:"note"`
	// Known: Text is a time; otherwise it only says that there is none yet.
	Known bool `json:"known"`
}

// PerfTimeOf says an estimate (app.EstimatePerf).
func PerfTimeOf(total time.Duration, runs int) PerfTime {
	t := PerfTime{Text: T("Time not known yet"), Note: Tf("Starts the game %d times, on a copy of the save", runs)}
	if total > 0 {
		t.Text, t.Known = Tf("About %s", AboutText(total)), true
	}
	return t
}

// PerfKeepText is what the running page says under it.
func PerfKeepText() string {
	return T("Stopping keeps the finished runs. Keep RimArcho open until it ends.")
}

// PerfRunState is a report being made, from app.PerfEvent.
type PerfRunState struct {
	Spec   app.PerfSpec
	Save   string // the save's name, for a report without one of its own
	Began  time.Time
	Expect time.Duration // the whole report's (0 unknown)
	Order  []int
	// Done are the finished runs' last events; Step is the current run's, begun at RunBegan.
	Done     []app.PerfEvent
	Step     app.LagStep
	RunBegan time.Time
}

// PerfProgress is the running page.
type PerfProgress struct {
	Name  string          `json:"name"`
	Kind  string          `json:"kind"`
	Chips []PerfRunMark   `json:"chips"`
	Done  []PerfRunResult `json:"done"`
	// Now names the run under way and Step what it does; Steps and At are that run's steps.
	Now   string   `json:"now,omitempty"`
	Step  string   `json:"step,omitempty"`
	Steps []string `json:"steps"`
	At    int      `json:"at"`
	Left  int      `json:"left"` // runs after this one
	Frac  float64  `json:"frac"`
	Time  string   `json:"time"`
	Keep  string   `json:"keep"`
}

// PerfRunResult is one finished run.
type PerfRunResult struct {
	Name   string `json:"name"`
	Text   string `json:"text"`
	Failed bool   `json:"failed,omitempty"`
	Errors bool   `json:"errors,omitempty"`
}

// Name is the report's name while it runs.
func (s *PerfRunState) Name() string {
	if s.Spec.Name != "" {
		return s.Spec.Name
	}
	return s.Save
}

// Left is how long the rest should take: as long as the finished runs took, or as the
// estimate says; 0 unknown.
func (s *PerfRunState) Left(now time.Time) time.Duration {
	each := time.Duration(0)
	if n := len(s.Done); n > 0 {
		each = s.RunBegan.Sub(s.Began) / time.Duration(n)
	} else if len(s.Order) > 0 {
		each = s.Expect / time.Duration(len(s.Order))
	}
	rest := each * time.Duration(len(s.Order)-len(s.Done))
	if rest <= 0 {
		return 0
	}
	return max(rest-now.Sub(s.RunBegan), time.Duration(len(s.Order)-len(s.Done)-1)*each+10*time.Second)
}

// Frac is how much of the whole is done.
func (s *PerfRunState) Frac(now time.Time) float64 {
	el, left := now.Sub(s.Began), s.Left(now)
	if left > 0 {
		return min(float64(el)/float64(el+left), 0.97)
	}
	return (float64(len(s.Done)) + LagFrac(s.stepAt(), 0, 0)) / float64(max(len(s.Order), 1))
}

func (s *PerfRunState) stepAt() int { return max(0, slices.Index(app.LagSteps, s.Step)) }

// side names run i's side: its letter, or its save in a growth report ("" a single run's).
func (s *PerfRunState) side(i int) string {
	switch s.Spec.Kind {
	case app.PerfCompare:
		return string(rune('A' + s.Order[i]))
	case app.PerfGrowth:
		return Tf("Save %d", s.Order[i]+1)
	}
	return ""
}

func (s *PerfRunState) runName(i int) string {
	n := 1
	for _, x := range s.Order[:i] {
		if x == s.Order[i] {
			n++
		}
	}
	return strings.TrimSpace(s.side(i) + " " + Tf("run %d", n))
}

// PerfProgressOf is the running page at now.
func PerfProgressOf(s *PerfRunState, now time.Time) *PerfProgress {
	p := &PerfProgress{Name: s.Name(), Kind: s.Spec.Kind, Chips: []PerfRunMark{}, Done: []PerfRunResult{}, Steps: LagStepLabels(), At: s.stepAt(), Frac: s.Frac(now), Keep: PerfKeepText()}
	for i, side := range s.Order {
		tag := perfTag(s.Spec.Kind, side)
		if tag == "" {
			tag = perfCount(int64(side + 1))
		}
		p.Chips = append(p.Chips, PerfRunMark{Tag: tag, Side: side, Tip: s.runName(i)})
	}
	for i, e := range s.Done {
		r := PerfRunResult{Name: s.runName(i), Failed: e.State == "failed", Errors: e.Errors > 0}
		r.Text = ErrorText(e.Error)
		if !r.Failed {
			r.Text = Tf("%s ticks/s", perfNum(e.TPS))
			if e.Errors > 0 {
				r.Text = joinFacts(r.Text, Tf("%d kinds of error", e.Errors))
			}
		}
		p.Chips[i].Failed = r.Failed
		p.Done = append(p.Done, r)
	}
	if n := len(s.Done); n < len(s.Order) {
		p.Now, p.Step, p.Left = s.runName(n), lagStepDoing(s.Step, s.Save), len(s.Order)-n-1
	}
	if left := s.Left(now); left > 0 {
		p.Time = Tf("About %s left", AboutText(left))
	} else {
		p.Time = Tf("%s so far", DurText(now.Sub(s.Began)))
	}
	return p
}

// PerfTaskLine is the report's line on the Background tasks page.
func PerfTaskLine(s *PerfRunState, now time.Time) string {
	line := LagTaskPhase(s.Step, s.Save, now.Sub(s.Began), s.Expect)
	if n := len(s.Order); n > 1 && len(s.Done) < n {
		line = joinFacts(Tf("%d of %d runs", len(s.Done)+1, n), line)
	}
	return line
}

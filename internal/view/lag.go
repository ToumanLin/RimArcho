package view

import (
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// LagView is Can it run's "What slows your game" card (16 §2.4, 19 §10): the newest lag
// analysis of this Game Config, its 3x speed and the Mods that took the most main-thread
// time, as bars. Supported is false on a game without the profiler (before 1.7); then
// Why says so and the card offers nothing.
type LagView struct {
	Supported bool   `json:"supported"`
	Why       string `json:"why,omitempty"`
	Has       bool   `json:"has"`              // an analysis is kept
	Report    string `json:"report,omitempty"` // its report (19 §10.1)
	Save      string `json:"save,omitempty"`
	When      string `json:"when,omitempty"` // "Dec 9 12:04"
	Deep      bool   `json:"deep,omitempty"`
	Complete  bool   `json:"complete,omitempty"`
	Stopped   string `json:"stopped,omitempty"` // why it ended before every speed was measured
	// Steam: the Mods that asked for Steam, which the analysis runs without; SteamTip names them.
	Steam    string `json:"steam,omitempty"`
	SteamTip string `json:"steamTip,omitempty"`
	// TPS: ticks per second at 3x; Target its full speed (perfTarget), 0 when unknown.
	TPS     float64  `json:"tps,omitempty"`
	Target  float64  `json:"target,omitempty"`
	FPS     float64  `json:"fps,omitempty"`
	Mods    []LagMod `json:"mods,omitempty"`
	More    int      `json:"more,omitempty"` // timed Mods not in Mods
	Game    float64  `json:"game,omitempty"` // the game's own timed share, 0..1
	Other   float64  `json:"other,omitempty"`
	Command string   `json:"command"`
	// Steps: the analysis's steps as the card and the task name them (app.LagSteps).
	Steps []string `json:"steps"`
	// Plan: what an analysis does, how long it takes and what it needs, as the
	// confirmation's fact lines; Expected its whole time in ms (0 unknown), for the running
	// card's bar; Keep says what closing RimArcho does to a running one (19 §10).
	Plan     []LagFact `json:"plan,omitempty"`
	Expected int64     `json:"expected,omitempty"`
	Keep     string    `json:"keep"`
	// SaveFrom: why Analyse loads the save it does (chosen, loaded last or the newest) and
	// when it was saved, beside its name in the confirmation; "" no save.
	SaveFrom string `json:"saveFrom,omitempty"`
}

// LagMod is one Mod's share of the sampled main-thread time (0..1) and its costliest method.
type LagMod struct {
	Name  string  `json:"name"`
	ID    string  `json:"id"` // packageId
	Share float64 `json:"share"`
	Top   string  `json:"top,omitempty"`
	Patch bool    `json:"patch,omitempty"` // most of it in Harmony patches
}

// LagFact is one line of the analysis's confirmation: a name and its value.
type LagFact struct {
	K string `json:"k"`
	V string `json:"v"`
}

// LagShown is how many Mods the card names.
const LagShown = 5

// lagView builds the card for st's Game Config.
func lagView(a *app.App, st *app.LoadoutState, mem *app.MemoryAssessment) *LagView {
	e := st.Ix.Env
	v := &LagView{Command: "archo lag <save> --deep", Steps: LagStepLabels(), Keep: LagKeepText()}
	if ok, why := app.LagSupported(e.GameVersion); !ok {
		v.Why = T("Needs RimWorld 1.7: older versions have no built-in profiler")
		_ = why // the CLI and MCP say it in full
		return v
	}
	v.Supported = true
	est := a.EstimateLag(e.ID)
	v.Plan, v.Expected = lagPlan(est, mem), est.Total.Milliseconds()
	r := a.LastLag(e.ID)
	if r == nil || r.Perf == nil {
		return v
	}
	p := r.Perf
	v.Has, v.Report, v.Save, v.Deep, v.Complete = true, r.Report, r.Save, p.Deep, p.Complete
	if !p.Complete {
		v.Stopped = perfStopped(p.Reason)
	}
	v.Steam, v.SteamTip = lagSteamText(r.SteamRefused)
	v.When = ShortDate(r.At) + " " + r.At.In(a.Loc).Format("15:04")
	v.Command = "archo lag --last"
	for _, s := range p.Stages {
		if s.Speed == "Superfast" {
			v.TPS, v.FPS, v.Target = s.TPS, s.FPS, perfTarget(s, speedMod(st))
		}
	}
	if c := p.Cost; c != nil && c.TotalMs > 0 {
		names := lagNames(st)
		for i, m := range c.Mods {
			if i >= LagShown {
				break
			}
			n := names[strings.ToLower(m.ID)]
			if n == "" {
				n = m.ID
			}
			v.Mods = append(v.Mods, LagMod{Name: n, ID: m.ID, Share: m.Share, Top: m.Top, Patch: m.PatchMs*2 > m.Ms})
		}
		v.More = c.ModCount - len(v.Mods)
		v.Game = c.GameMs / c.TotalMs
		v.Other = c.UnattributedMs / c.TotalMs
	}
	return v
}

// lagSteamText names the Mods that asked for Steam, which an analysis runs without, and its
// hover when there are several.
func lagSteamText(mods []string) (text, tip string) {
	switch n := len(mods); {
	case n == 1:
		return Tf("%s asked for Steam, which the analysis runs without: its time may differ in your game", mods[0]), ""
	case n > 1:
		return Tf("%d Mods asked for Steam, which the analysis runs without: their time may differ in your game", n), strings.Join(mods, "\n")
	}
	return "", ""
}

// lagSaveFrom is LagView.SaveFrom: "Newest save · Saved Dec 25 19:20".
func lagSaveFrom(a *app.App, from string, at time.Time) string {
	if at.IsZero() {
		return from
	}
	return from + " · " + Tf("Saved %s", ShortDate(at)+" "+at.In(a.Loc).Format("15:04"))
}

// LagNewest is v with the newest save as the one Analyse loads, and that save's name.
func LagNewest(a *app.App, st *app.LoadoutState, v *LagView) (*LagView, string) {
	name, at := a.NewestSave(st)
	if name == "" || v == nil || !v.Supported {
		return v, ""
	}
	c := *v
	c.SaveFrom = lagSaveFrom(a, T("Newest save"), at)
	return &c, name
}

// lagNames maps the packageIds of st's Mods to their display names.
func lagNames(st *app.LoadoutState) map[string]string {
	out := map[string]string{}
	for _, m := range st.Ix.Mods {
		k := strings.ToLower(m.PackageID)
		if _, ok := out[k]; !ok { // Core and the DLCs have no name of their own in About.xml
			out[k] = m.DisplayName()
		}
	}
	return out
}

// lagStepLabel names the analysis's steps (app.LagSteps).
var lagStepLabel = map[app.LagStep]string{
	app.LagStart:  "Start the game",
	app.LagLoad:   "Load the save",
	app.LagRecord: "Measure",
	app.LagRead:   "Read the results",
}

// LagStepLabels are the steps' names in order.
func LagStepLabels() []string {
	out := make([]string, len(app.LagSteps))
	for i, s := range app.LagSteps {
		out[i] = T(lagStepLabel[s])
	}
	return out
}

// LagKeepText is what closing RimArcho does to a running analysis: the window's close
// stops its task, and the child that runs the test run is tied to the window (app.ChildPerf).
func LagKeepText() string {
	return T("Keep RimArcho open until it ends: closing it stops the test run and its game.")
}

// lagStepDoing is the step under way, as the task's line says it.
func lagStepDoing(s app.LagStep, save string) string {
	switch s {
	case app.LagLoad:
		return Tf("Loading %s", save)
	case app.LagRecord:
		return T("Measuring the game's speed and each Mod's time")
	case app.LagRead:
		return T("Reading the results")
	}
	return T("Starting the game without Steam")
}

// LagTaskPhase is a running analysis's task line: its step and its time against the
// expected one (0: unknown).
func LagTaskPhase(s app.LagStep, save string, elapsed, expected time.Duration) string {
	return joinFacts(lagStepDoing(s, save), lagTimeText(elapsed, expected))
}

func lagTimeText(elapsed, expected time.Duration) string {
	if expected <= 0 {
		return Tf("%s so far", DurText(elapsed))
	}
	return Tf("%s of about %s", DurText(elapsed), AboutText(expected))
}

// LagFrac is a running analysis's progress (0..1) in step n of len(app.LagSteps): its time
// against the expected one, never behind the steps it finished and never full before it
// ends; without an estimate, the middle of its step.
func LagFrac(n int, elapsed, expected time.Duration) float64 {
	k := float64(len(app.LagSteps))
	if expected <= 0 {
		return (float64(n) + 0.5) / k
	}
	return max(float64(n)/k, min(float64(elapsed)/float64(expected), 0.95))
}

// AboutText is an estimate's duration in whole minutes ("about" goes with it in the text);
// under a minute in seconds.
func AboutText(d time.Duration) string {
	if d < time.Minute {
		return Tf("%d s", int(d.Round(time.Second)/time.Second))
	}
	return Tf("%d min", int((d+30*time.Second)/time.Minute))
}

// lagPlan is the confirmation's lines: what it does, its time (and where that comes from),
// its limit and its memory (where that comes from).
func lagPlan(est app.LagEstimate, mem *app.MemoryAssessment) []LagFact {
	facts := []LagFact{{T("What it does"), T("Runs the real game: starts RimWorld without Steam, with Archo Monitor's profiler, loads the save, measures it at three speeds and times every Mod's code, then closes the game.")}}
	switch est.From {
	case "analysis":
		facts = append(facts, LagFact{T("Time"), Tf("About %s, as the last analysis took.", AboutText(est.Total))})
	case "test run":
		facts = append(facts, LagFact{T("Time"), Tf("About %s: loading took %s in the last test run, measuring about %s (longer on a slow machine).", AboutText(est.Total), DurText(est.Load), AboutText(est.Record))})
	default:
		facts = append(facts, LagFact{T("Time"), Tf("As long as the game takes to load the save, then about %s of measuring (longer on a slow machine).", AboutText(est.Record))})
	}
	facts = append(facts, LagFact{T("At most"), Tf("%s, then the game is stopped.", AboutText(est.Limit))})
	if m := lagMemoryText(est, mem); m != "" {
		facts = append(facts, LagFact{T("Memory"), m})
	}
	return facts
}

// lagMemoryText is the memory the test run's game needs: its peak in the last test run,
// else what the game used in play last time (Archo Monitor), else the list's estimate;
// with the RAM available now when known.
func lagMemoryText(est app.LagEstimate, mem *app.MemoryAssessment) string {
	need := ""
	switch {
	case est.PeakMB > 0:
		need = Tf("About %s, as the last test run's game used.", SizeText(est.PeakMB<<20))
	case mem != nil && mem.LastRun != nil && mem.LastRun.SameCount && mem.LastRun.Play != nil:
		need = Tf("About %s, as the game used in play last time (Archo Monitor).", SizeText(mem.LastRun.Play.InTaskManager()))
	case mem != nil && mem.Estimated && mem.WorkingSetHigh > 0:
		need = Tf("About %s, estimated from the list's files.", costRange(mem.WorkingSetLow, mem.WorkingSetHigh))
	default:
		return ""
	}
	if mem != nil && mem.Hardware.TotalRAM > 0 && mem.RAMBudget > 0 {
		need = joinFacts(need, Tf("Available now: %s.", SizeText(mem.RAMBudget)))
	}
	return need
}

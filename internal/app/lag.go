package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// The lag analysis (19 §10): "why is my colony laggy". A test run (20 §2) loads a save in
// the run's own data with Archo Monitor's -archoperf switch; Monitor samples the game paused,
// at 1x and at 3x with Waylith's frame profiler (1.7 only), with deep also times every
// Mod's Harmony patches and its own tick, update, draw and GUI methods, writes one perf
// record and quits. The newest result is kept per Game Config for Can it run (16 §2.4).

// LagMonitorMin is the first Archo Monitor version with the analysis.
const LagMonitorMin = "0.15.0"

// lagTicks keeps the test run from stopping at an autosave: Monitor quits the game itself.
const lagTicks = 100_000_000

// lagAfterLoad is how long the run may take once the save is loaded: Monitor's stages
// (paused, 1x, 3x, and with deep up to six more) take a few minutes, but they count frames,
// so a slow machine takes far longer (0.6 fps on a VM's software renderer: 10 min, VM
// 2026-12-15 Linux bug 3). The run's limit is this plus twice the last load time, not the
// ticks' share (20 §2); the card's Stop ends it sooner.
const lagAfterLoad = 30 * time.Minute

// lagMetaKey stores the newest analysis of a Game Config.
func lagMetaKey(envID string) string { return "lag:" + envID }

// lagPrevKey keeps the analysis before the newest, which the performance page compares
// the newest with (16 §2.4.1).
func lagPrevKey(envID string) string { return "lag-prev:" + envID }

// LagOptions picks the Game Config, the plan and the save; Deep adds method timing. Step
// hears the analysis's steps as they begin (LagSteps).
type LagOptions struct {
	Env, Plan, Save string
	Deep            bool
	Timeout         time.Duration
	Progress        func(string)
	Step            func(LagStep)
}

// LagStep is one step of an analysis, in the order LagSteps gives.
type LagStep string

const (
	LagStart  LagStep = "start"  // preparing the test data and starting the game, to its menu
	LagLoad   LagStep = "load"   // the game logged that it loads the save
	LagRecord LagStep = "record" // the save is loaded: Monitor waits for the map, then samples
	LagRead   LagStep = "read"   // the game quit: reading Monitor's record and the test log
)

// LagSteps are the steps in order.
var LagSteps = []LagStep{LagStart, LagLoad, LagRecord, LagRead}

// lagStepOf is the analysis step a test run phase begins (gametest.Phase*).
var lagStepOf = map[string]LagStep{gametest.PhaseLoading: LagLoad, gametest.PhaseLoaded: LagRecord, gametest.PhaseExited: LagRead}

// The recording Archo Monitor does once the map is up (monitor/src/Perf.cs): it waits 300
// frames (about 5 s at 60 fps), then runs Paused, 1x and 3x, each a 2 s warm-up and a 12 s
// sample; deep adds one 3x stage per batch of methods, at most 6 (19 §10). A slow computer
// takes longer: 30 s in place of the 300 frames, and up to 60 s a sample (PerfMath.cs).
const (
	lagReadyWait   = 5 * time.Second
	lagStageLength = 14 * time.Second
	lagSpeedStages = 3
	lagDeepBatches = 6
)

// LagRecordTime is the longest the recording takes at 3 frames a second or more (Monitor's
// stages; deep: all its batches).
func LagRecordTime(deep bool) time.Duration {
	n := lagSpeedStages
	if deep {
		n += lagDeepBatches
	}
	return lagReadyWait + time.Duration(n)*lagStageLength
}

// LagEstimate is what an analysis of a Game Config should take, from its earlier test runs
// (their report.json): the time, the time limit, and the game's peak memory.
type LagEstimate struct {
	// From: "analysis" (the newest earlier lag analysis, Total its whole run), "test run"
	// (the newest earlier save run: Load its load time, Total that plus the recording), or ""
	// (none: Load and Total unknown, 0).
	From   string        `json:"from,omitempty"`
	Load   time.Duration `json:"load,omitempty"`
	Record time.Duration `json:"record"`
	Total  time.Duration `json:"total,omitempty"`
	// Limit: the run's time limit, after which the game is stopped (testRunTimeout).
	Limit time.Duration `json:"limit"`
	// PeakMB: the game's peak memory in that run; 0 unknown.
	PeakMB int64 `json:"peakMB,omitempty"`
}

// EstimateLag reads the Game Config's earlier test runs for a new deep analysis.
func (a *App) EstimateLag(envID string) LagEstimate {
	runs := filepath.Join(a.Home, "tests", envID, "runs")
	e := LagEstimate{Record: LagRecordTime(true), Limit: testRunTimeout(runs, "", "save", lagTicks, lagAfterLoad)}
	entries, _ := os.ReadDir(runs)
	slices.Reverse(entries)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(runs, entry.Name(), "report.json"))
		if err != nil {
			continue
		}
		var rep struct {
			Status       string       `json:"status"`
			Args         []string     `json:"args"`
			Save         *TestRunSave `json:"save"`
			LoadSeconds  float64      `json:"load_seconds"`
			TotalSeconds float64      `json:"total_seconds"`
			PeakMemoryMB int64        `json:"peak_memory_mb"`
		}
		if json.Unmarshal(b, &rep) != nil || rep.Save == nil {
			continue
		}
		secs := func(s float64) time.Duration { return time.Duration(s * float64(time.Second)).Round(time.Second) }
		if slices.Contains(rep.Args, "-archoperf=deep") && rep.Status == "exited" && rep.TotalSeconds > 0 {
			// Monitor quits the game when it is done: a whole analysis
			e.From, e.Load, e.Total, e.PeakMB = "analysis", secs(rep.LoadSeconds), secs(rep.TotalSeconds), rep.PeakMemoryMB
			return e
		}
		switch rep.Status {
		case "save", "incomplete":
			if rep.LoadSeconds > 0 {
				e.From, e.Load, e.PeakMB = "test run", secs(rep.LoadSeconds), rep.PeakMemoryMB
				e.Total = e.Load + e.Record
				return e
			}
		}
	}
	return e
}

// LagResult is one analysis: the save, when, the perf record and the test run's status.
type LagResult struct {
	Env       string    `json:"env"`
	EnvID     string    `json:"env_id"`
	Plan      string    `json:"plan"`
	Save      string    `json:"save"`
	At        time.Time `json:"at"`
	Deep      bool      `json:"deep"`
	RunStatus string    `json:"run_status,omitempty"`
	RunDir    string    `json:"run_dir,omitempty"`
	// SteamRefused: the Mods that asked for Steam in vain, so their time may differ (20 §2).
	SteamRefused []string         `json:"steam_refused,omitempty"`
	Perf         *logs.PerfRecord `json:"perf"`
}

// LagSupported says whether a game version has the profiler the analysis needs (1.7 and
// later run on Waylith); the reason when it has not.
func LagSupported(gameVersion string) (bool, string) {
	v := env.ParseVersion(gameVersion)
	if v.Major > 1 || v.Major == 1 && v.Minor >= 7 {
		return true, ""
	}
	return false, fmt.Sprintf("the lag analysis needs RimWorld 1.7 or later (its built-in profiler); this Game Config runs %s", orUnknown(gameVersion))
}

func orUnknown(s string) string {
	if s == "" {
		return "an unknown version"
	}
	return s
}

// AnalyzeLag runs the analysis on o.Save and keeps the result for the Game Config.
func (a *App) AnalyzeLag(ctx context.Context, o LagOptions) (*LagResult, error) {
	if strings.TrimSpace(o.Save) == "" {
		return nil, errors.New("the lag analysis needs a save: give its name, saves reference or .rws path")
	}
	prev := a.EnvName
	if o.Env != "" {
		a.EnvName = o.Env
		defer func() { a.EnvName = prev }()
	}
	e, err := a.Env()
	if err != nil {
		return nil, err
	}
	if ok, why := LagSupported(e.GameVersion); !ok {
		return nil, errors.New(why)
	}
	if err := a.lagNeedsMonitor(o.Plan); err != nil {
		return nil, err
	}
	mode := "-archoperf"
	if o.Deep {
		mode = "-archoperf=deep"
	}
	var onPhase func(string)
	if o.Step != nil {
		o.Step(LagStart)
		onPhase = func(p string) {
			if s, ok := lagStepOf[p]; ok {
				o.Step(s)
			}
		}
	}
	log := filepath.Join(a.Home, "tests", e.ID, "userdata", "ArchoMonitor.log")
	before := stampOf(log)
	r, runErr := a.TestRun(ctx, TestRunOptions{Plan: o.Plan, Save: o.Save, Ticks: lagTicks, Timeout: o.Timeout,
		Progress: o.Progress, GameArgs: []string{mode}, AfterLoad: lagAfterLoad, OnPhase: onPhase})
	if r == nil {
		if runErr == nil {
			runErr = errors.New("the test run did not start")
		}
		return nil, runErr
	}
	rec, step, err := perfSince(log, before)
	if (err != nil || rec == nil) && lagRunFailed(r.Status) {
		// The game never got to the save: the run's own reason, not Monitor's version.
		why := r.NotTested
		if why == "" {
			why = "the test run ended " + r.Status
		}
		if step != nil {
			// Monitor's last progress line: where it stopped (waiting for the map, a stage)
			why += "; Archo Monitor's last step: " + step.Step + " " + step.Text
		}
		return nil, errors.Join(fmt.Errorf(LagNotRun, why, r.LogPath), runErr)
	}
	if err != nil || rec == nil {
		why := "Archo Monitor wrote no analysis"
		if !planHasMonitor(r) {
			why = "Archo Monitor was not in the tested list"
		} else if step != nil {
			why += "; its last step: " + step.Step + " " + step.Text
		}
		return nil, errors.Join(fmt.Errorf("%s (needs Archo Monitor %s or later in the list; the run ended %s, its log: %s)", why, LagMonitorMin, r.Status, r.LogPath), runErr, err)
	}
	res := &LagResult{Env: e.Name, EnvID: e.ID, Plan: r.Plan, Save: lagSaveName(r, o.Save, rec), At: a.Now(), Deep: rec.Deep,
		RunStatus: r.Status, RunDir: r.RunDir, SteamRefused: r.steamRefused(), Perf: rec}
	if err := a.keepLag(res); err != nil {
		return nil, err
	}
	return res, nil
}

// lagNeedsMonitor refuses an analysis of a list without Archo Monitor before anything starts:
// without it nothing measures and nothing quits the game, so the run only ended at its time
// limit, half an hour later.
func (a *App) lagNeedsMonitor(plan string) error {
	st, err := a.Loadout()
	if err != nil {
		return err
	}
	if plan != "" {
		p, err := a.FindPlan(plan)
		if err != nil {
			return err
		}
		if st, err = a.PlanState(st, p); err != nil {
			return err
		}
	}
	if st.Plan == nil {
		return nil // the test run says so
	}
	for _, e := range st.List {
		if IsMonitor(st.Ix.ByID[e.Instance]) {
			return nil
		}
	}
	return fmt.Errorf("the lag analysis needs Archo Monitor %s or later in the list, and %s does not have it: nothing was started (archo monitor add puts it in the current list)", LagMonitorMin, PlanRef(st.Plan))
}

func (a *App) keepLag(res *LagResult) error {
	b, err := json.Marshal(res)
	if err == nil {
		err = a.Store.RotateMeta(lagMetaKey(res.EnvID), lagPrevKey(res.EnvID), string(b))
	}
	if err != nil {
		return fmt.Errorf("Analysis not saved (any results shown are older): %w", err)
	}
	return nil
}

// LastLag is the newest analysis kept for the Game Config with this id (nil: none).
func (a *App) LastLag(envID string) *LagResult { return a.keptLag(lagMetaKey(envID)) }

// PrevLag is the analysis before the newest (nil: none).
func (a *App) PrevLag(envID string) *LagResult { return a.keptLag(lagPrevKey(envID)) }

func (a *App) keptLag(key string) *LagResult {
	v := a.Store.Meta(key)
	if v == "" {
		return nil
	}
	var r LagResult
	if json.Unmarshal([]byte(v), &r) != nil || r.Perf == nil {
		return nil
	}
	return &r
}

// perfSince is newestPerf of a log written after before. The test data folder is kept between
// runs, so when Archo Monitor did not start (not in the list, or the game crashed first) the
// log there is the last analysis's: its record is not this run's.
func perfSince(path string, before fileStamp) (*logs.PerfRecord, *logs.PerfStep, error) {
	if now := stampOf(path); now == before {
		return nil, nil, nil
	}
	return newestPerf(path)
}

// newestPerf is the log's newest perf record, and Monitor's last progress line (nil: none).
func newestPerf(path string) (*logs.PerfRecord, *logs.PerfStep, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, nil, err
	}
	mr, err := logs.ReadMonitorRecords(path, nil)
	if err != nil || mr == nil {
		return nil, nil, err
	}
	if len(mr.Perf) == 0 {
		return nil, mr.PerfStep, nil
	}
	p := mr.Perf[len(mr.Perf)-1]
	return &p, mr.PerfStep, nil
}

// lagRunFailed: a test run status that means the game never loaded the save, so Archo
// Monitor could not analyse it whatever its version.
func lagRunFailed(status string) bool {
	switch status {
	case "start-failed", "offline-failed", "timeout", "crashed":
		return true
	}
	return false
}

func planHasMonitor(r *TestRunReport) bool {
	for _, l := range r.Loaded {
		if strings.EqualFold(l.PackageID, MonitorPackage) {
			return true
		}
	}
	return len(r.Loaded) == 0 // unknown: do not claim it was missing
}

func lagSaveName(r *TestRunReport, asked string, rec *logs.PerfRecord) string {
	switch {
	case r.Save != nil && r.Save.Name != "":
		return r.Save.Name
	case rec.Save != "" && rec.Save != "autostart":
		return rec.Save
	}
	return strings.TrimSuffix(filepath.Base(asked), ".rws")
}

// readLagOutput passes each step `archo lag` prints to step and returns its last other line.
func readLagOutput(out io.Reader, step func(LagStep)) string {
	return readSteps(out, lagStepLine(step))
}

func lagStepLine(step func(LagStep)) func(string) bool {
	return func(l string) bool {
		s, ok := strings.CutPrefix(l, LagStepLine(""))
		if ok && step != nil && slices.Contains(LagSteps, LagStep(s)) {
			step(LagStep(s))
		}
		return ok
	}
}

// readSteps gives each line to step, which takes a progress line, and returns the last
// other one.
func readSteps(out io.Reader, step func(line string) bool) string {
	last := ""
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" && !step(l) {
			last = l
		}
	}
	_, _ = io.Copy(io.Discard, out) // past a line too long to scan: the child must not block
	return last
}

// LagStepLine is the progress line `archo lag` prints as a step begins; ChildLag reads it.
func LagStepLine(s LagStep) string { return "progress: lag " + string(s) }

// ChildLag runs `archo lag <save> --deep` for envName in a hidden child process, as the
// window runs its other long jobs, passes each step it begins to step, and returns its last
// output line on failure. The child, and the game it starts (tied to it, 20 §2), end with
// ctx and with this process however it ends: no analysis outlives the window that started it.
func ChildLag(ctx context.Context, exe, home, envName, save string, step func(LagStep)) error {
	args := []string{"lag", save, "--deep"}
	if envName != "" {
		args = append(args, "--env", envName)
	}
	return childSteps(ctx, exe, home, args, lagStepLine(step))
}

// childSteps runs a long archo command in a hidden child process that ends with ctx and with
// this process, gives step its lines (readSteps), and returns its last other line on failure.
func childSteps(ctx context.Context, exe, home string, args []string, step func(line string) bool) error {
	return childStepsStop(ctx, exe, home, args, step, false)
}

// stopOnStdinEnv tells a child that the end of its input is a stop (StopOnStdin).
const stopOnStdinEnv = "RIMARCHO_STOP_ON_STDIN"

// askedStopWait is what a child asked to stop gets to keep what it has, before it is killed.
const askedStopWait = 20 * time.Second

// StopOnStdin is ctx, cancelled as well when the window that started this child asks it to
// stop by closing its input; without one asking, ctx itself.
func StopOnStdin(ctx context.Context) context.Context {
	if os.Getenv(stopOnStdinEnv) == "" {
		return ctx
	}
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		cancel()
	}()
	return ctx
}

// childStepsStop is childSteps; ask: a stop asks the child to end by itself (StopOnStdin), so
// that it keeps what it has, and kills it only when it does not within askedStopWait.
func childStepsStop(ctx context.Context, exe, home string, args []string, step func(line string) bool, ask bool) error {
	if exe == "" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return err
		}
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Env = ChildEnv(home)
	hideWindow(cmd)
	tieChildBeforeStart(cmd)
	if ask {
		cmd.Env = append(cmd.Env, stopOnStdinEnv+"=1")
		in, err := cmd.StdinPipe()
		if err != nil {
			return err
		}
		cmd.Cancel = in.Close
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	cmd.WaitDelay = 5 * time.Second
	if ask {
		cmd.WaitDelay = askedStopWait
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	tieChild(cmd.Process.Pid)
	// A stop kills the child, but a process the game started can still hold the pipe (Linux:
	// no job object takes it down), so reading would wait for an end that never comes and the
	// window would never hear that the analysis ended (VM 2026-12-15 Linux bug 1). The stop
	// closes the pipe, and Wait gives up on it after a few seconds.
	stopRead := context.AfterFunc(ctx, func() {
		if ask { // it still tells how far it is, and ends the pipe itself
			time.AfterFunc(askedStopWait+time.Second, func() { _ = out.Close() }) // not scheduled: ends the stopped child's read
			return
		}
		_ = out.Close()
	})
	defer stopRead()
	last := readSteps(out, step)
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if last == "" {
			return err
		}
		return fmt.Errorf("%s", last)
	}
	return nil
}

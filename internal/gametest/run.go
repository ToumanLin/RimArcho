// Package gametest runs RimWorld with isolated data and captures startup logs (20 §2).
package gametest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
)

type Options struct {
	GameRoot, GameVersion string
	// The caller writes DataDir/Config/ModsConfig.xml before Run. Caches are reused.
	DataDir string
	// RunDir receives Player.log, combined stdout/stderr in stdout.log, and result.json.
	// These three files are replaced on each run.
	RunDir string
	Map    bool
	// Save: a save file to load instead of the main menu or a test map. It is copied into
	// DataDir/Saves as autostart.rws and Prefs.xml turns dev mode on, so the game loads it
	// at startup (20 §2).
	Save string
	// Ticks: play this many game ticks on the test map or the loaded save, then stop:
	// Prefs.xml sets the autosave interval to Ticks, and the first autosave marks them
	// played (20 §2). 0 stops once the map has been quiet for MapQuiet.
	Ticks int
	// Probe: run a test map (Map is implied) with -probequit until the probe's RESULT or
	// EXCEPTION line, then wait up to Settle for the game to quit by itself (20 §3).
	Probe bool
	// Zero durations use defaults of 10m, 5s (15s in a probe run) and 15s. Negative values are rejected.
	Timeout, Settle, MapQuiet time.Duration
	// ExtraArgs cannot override the managed data, log or quicktest arguments.
	ExtraArgs []string
	Now       func() time.Time
	// Start replaces cmd.Start and must start the supplied command on success.
	Start func(*exec.Cmd) error
	// Offline: a 1.7 run that never reaches Steam: the startup hook (testhook/) makes
	// Offline.Mods the game's Mods folder and skips SteamManager.InitIfNeeded (20 §2). Ignored
	// for a game without the 1.7 entry point; the caller says so.
	Offline *Offline
	// SelfCheck: in an offline run, ask the hook for the cost-list and recipe self-checks on
	// arrival (20 §2).
	SelfCheck bool
	// Hidden: start the game on a desktop of its own (Windows), so no window shows and the
	// focus is never taken (20 §2). StartHidden replaces that start in tests.
	Hidden      bool
	StartHidden func(*exec.Cmd) (Process, string, error)
	// TieToOwner replaces the tie that kills the game when RimArcho ends (tests).
	TieToOwner func(pid int) error
	// DisplaysOff replaces the check whether the displays are off (tests); see ShotSkipped.
	DisplaysOff func() bool
	// OnPhase hears how far a save run is, once each, never going back: PhaseLoading (the game
	// logged that it loads the save), PhaseLoaded (its log has been quiet LoadedQuiet since)
	// and PhaseExited (the game ended by itself). The lag analysis shows them (19 §10).
	OnPhase func(string)
	// UntilExit: a menu run ends when the game quits by itself, not at the menu (Archo Monitor
	// quits it, 19 §2). Watch is asked on every sample; the word it returns stops the game and
	// becomes the status.
	UntilExit bool
	Watch     func() string
	// Language: the language folder the game runs in, "" English.
	Language string
	// keep: a resident session's start (Start): at the menu the game is kept, not stopped.
	keep bool
}

// The phases OnPhase hears.
const (
	PhaseLoading = "loading"
	PhaseLoaded  = "loaded"
	PhaseExited  = "exited"
)

// LoadedQuiet is how long the log stays quiet after the save's load marker before the save
// counts as loaded for OnPhase.
const LoadedQuiet = 5 * time.Second

type Result struct {
	Links        []*source.LinkInfo `json:"links,omitempty"`
	Status       string             // menu, map, save, probe, timeout, exited or start-failed
	ExitCode     *int
	LoadSeconds  float64 // launch to arrival: the menu marker, a quiet map or save, the first autosave, or the probe's last line
	TotalSeconds float64
	// Phase is the furthest boundary the run reached: loading, menu (Knowledge.xml written),
	// new ("Initializing new game") or save ("Loading game from file").
	Phase string
	// MapSeconds: from the new-game marker (the load marker in a save run) to the stop; 0
	// when the marker never appeared.
	MapSeconds float64
	// TicksReached: Ticks, when the first autosave showed they were played.
	TicksReached int
	// LastLine: the log's last line, for a run that did not arrive (timeout, exited).
	LastLine string
	// StallSeconds: the longest time the log did not grow while the game loaded (launch to
	// the menu, new-game or load marker), or, in a timeout, until the end; 0 when under
	// StallMin. A paused window or a hang looks like this (20 §2).
	StallSeconds float64 `json:",omitempty"`
	// State: the program state the test hook answered with at the timeout (Playing, Entry …),
	// from the game's main loop; "" when it did not answer. A playing game whose log was
	// quiet was not stuck or paused (Linux VM round 2026-12-14).
	State string `json:",omitempty"`
	// CPUGPU: the device a 1.7 game draws with when its log names a CPU device (llvmpipe,
	// lavapipe, WARP): software rendering, many times slower than a graphics card.
	CPUGPU string `json:",omitempty"`
	// CrashReport: the report a crashed 1.7 game wrote ("Crash report written to:"); with
	// status crashed, the game was stopped at its "has crashed!" line (20 §2).
	CrashReport  string `json:",omitempty"`
	PeakMemoryMB int64
	LogPath      string
	Args         []string
	Exe          string
	Waylith      bool
	// Offline: an offline run's evidence that Steam was not reached (20 §2).
	Offline *OfflineEvidence `json:",omitempty"`
	// Desktop: the hidden desktop the game ran on; "" when it ran visibly.
	Desktop string `json:",omitempty"`
	// Screenshots: the game's own screenshots of an offline run, taken on arrival or at a timeout.
	Screenshots []string `json:",omitempty"`
	// ShotSkipped: why no screenshot was asked for (DisplaysOffNote).
	ShotSkipped string `json:",omitempty"`
	// SelfCheck: the hook's cost-list and recipe self-checks of an offline map run.
	SelfCheck *SelfCheck `json:",omitempty"`
}

// Run waits for the menu, a quiet test map or save, the first autosave or a probe's last
// line, then kills and reaps the process. Timeout and early exit return a result with no
// error; cancellation returns ctx.Err(). Invalid options and setup failures return no
// result. Start failures return both.
func Run(ctx context.Context, o Options) (result *Result, runErr error) {
	_, result, runErr = run(ctx, o)
	return result, runErr
}

// run is Run; with o.keep, a game that reached the menu is returned alive with its captures open.
func run(ctx context.Context, o Options) (kept *gameRun, result *Result, runErr error) {
	if err := validateOptions(o); err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	links, err := source.CheckModsLinks(env.ModsDir(o.GameRoot))
	if err != nil {
		return nil, nil, err
	}
	// Broken links do not stop a run (09 §2 "Warnings, not refusals"): the game does not see
	// their Mods, and the result lists them.
	if err := preparePaths(&o); err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	applyDefaults(&o)
	if err := prepareData(o); err != nil {
		return nil, nil, err
	}
	g := &gameRun{o: o, knowledge: filepath.Join(o.DataDir, "Config", "Knowledge.xml"),
		saves: filepath.Join(o.DataDir, "Saves"), logPath: filepath.Join(o.RunDir, "Player.log")}
	g.logFile, err = os.Create(g.logPath)
	if err != nil {
		return nil, nil, fmt.Errorf("gametest: create log %q: %w", g.logPath, err)
	}
	defer func() {
		if g.logFile != nil && !g.kept {
			runErr = errors.Join(runErr, g.logFile.Close())
		}
	}()
	g.stdout, err = os.Create(filepath.Join(o.RunDir, "stdout.log"))
	if err != nil {
		return nil, nil, fmt.Errorf("gametest: create stdout capture: %w", err)
	}
	defer func() {
		if !g.kept {
			runErr = errors.Join(runErr, g.stdout.Close())
		}
	}()
	if err := g.buildCommand(); err != nil {
		return nil, nil, err
	}
	if o.Offline != nil && g.waylith {
		if err := checkHooksAllowed(o.GameRoot); err != nil {
			return nil, nil, err
		}
		if err := offlineHook(g.cmd, o.RunDir, o.Offline); err != nil {
			return nil, nil, err
		}
	}
	g.launch = o.Now()
	g.result = &Result{Status: "start-failed", LogPath: g.logPath, Args: g.args, Exe: g.exe, Waylith: g.waylith, Links: links}
	if o.Offline != nil && g.waylith {
		g.result.Offline = &OfflineEvidence{}
	}
	g.tail = logTail{probe: o.Probe}
	defer func() {
		if err := g.saveResult(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("gametest: save result: %w", err))
		}
	}()
	if err := g.attachLog(); err != nil {
		return nil, g.result, err
	}
	if err := g.start(); err != nil {
		return nil, g.result, fmt.Errorf("gametest: start %q: %w", g.exe, err)
	}
	g.done = make(chan error, 1)
	go func() { g.done <- g.proc.Wait() }()
	tie := o.TieToOwner
	if tie == nil {
		tie = tieToOwner
	}
	if err := tie(g.proc.Pid()); err != nil {
		// A game that could outlive RimArcho is not run (20 §2).
		g.result.Status = "start-failed"
		return nil, g.result, errors.Join(err, g.stop())
	}
	g.sample()
	err = g.wait(ctx)
	if g.kept {
		return g, g.result, err
	}
	return nil, g.result, err
}

// start starts the game visibly or on a hidden desktop.
func (g *gameRun) start() error {
	if !g.o.Hidden {
		if err := g.o.Start(g.cmd); err != nil {
			return err
		}
		g.proc = cmdProcess{g.cmd}
		return nil
	}
	start := g.o.StartHidden
	if start == nil {
		start = startHidden
	}
	p, desktop, err := start(g.cmd)
	if err != nil {
		return err
	}
	g.proc, g.result.Desktop = p, desktop
	return nil
}

// validateOptions rejects negative durations, contradictory modes and extra arguments that override managed ones.
func validateOptions(o Options) error {
	if o.Timeout < 0 || o.Settle < 0 || o.MapQuiet < 0 || o.Ticks < 0 {
		return fmt.Errorf("gametest: durations and ticks must not be negative")
	}
	if o.Save != "" && (o.Map || o.Probe) {
		return fmt.Errorf("gametest: a save run loads the save, not a test map")
	}
	if o.UntilExit && (o.Map || o.Save != "" || o.Probe) {
		return fmt.Errorf("gametest: a run until the game quits stays at the menu")
	}
	if o.Ticks > 0 && o.Probe {
		return fmt.Errorf("gametest: a probe run ends at the probe's last line, not after ticks")
	}
	for _, arg := range o.ExtraArgs {
		key, _, _ := strings.Cut(strings.ToLower(strings.TrimLeft(arg, "-/")), "=")
		switch key {
		case "savedatafolder", "logfile", "nofilelog", "quicktest", "probequit":
			return fmt.Errorf("gametest: extra argument %q overrides a managed option", arg)
		}
	}
	return nil
}

// applyDefaults fills zero options with their defaults; a probe run implies a test map.
func applyDefaults(o *Options) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Start == nil {
		o.Start = (*exec.Cmd).Start
	}
	if o.Timeout == 0 {
		o.Timeout = 10 * time.Minute
	}
	if o.Probe {
		o.Map = true
	}
	if o.Settle == 0 {
		o.Settle = 5 * time.Second
		if o.Probe {
			o.Settle = 15 * time.Second
		}
	}
	if o.MapQuiet == 0 {
		o.MapQuiet = 15 * time.Second
	}
	if o.GameVersion == "" {
		o.GameVersion = env.ReadGameVersion(o.GameRoot)
	}
}

// prepareData creates the data and run folders, resets preferences and saves, and removes the old menu marker.
func prepareData(o Options) error {
	for _, dir := range []string{filepath.Join(o.DataDir, "Config"), o.RunDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("gametest: create %q: %w", dir, err)
		}
	}
	if err := resetPreferences(o.DataDir); err != nil {
		return err
	}
	if err := prepareSaves(filepath.Join(o.DataDir, "Saves"), o.Save); err != nil {
		return err
	}
	// Every run writes its own Prefs.xml after the reset, so the game keeps running while its
	// window is unfocused. Dev mode loads Saves/autostart.rws at startup: only a save run has it.
	if err := writeRunPreferences(o.DataDir, o.Save != "", o.Ticks, o.Language); err != nil {
		return err
	}
	knowledge := filepath.Join(o.DataDir, "Config", "Knowledge.xml")
	if err := os.Remove(knowledge); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("gametest: remove old marker %q: %w", knowledge, err)
	}
	return nil
}

// gameRun is the state of one started game: its command, captures, log tail and result.
type gameRun struct {
	o                         Options
	knowledge, saves, logPath string
	logFile, stdout           *os.File
	exe                       string
	args                      []string
	waylith                   bool
	cmd                       *exec.Cmd
	proc                      Process
	console                   *consoleLog
	done                      chan error
	launch                    time.Time
	menuAt, menuSeen, probeAt time.Time
	tail                      logTail
	played                    autosave
	stall                     time.Duration // the longest quiet log so far (noteStall)
	said                      int           // the phases OnPhase has heard (tellPhase)
	result                    *Result
	kept                      bool // a resident session's game, left running at the menu (Start)
}

// buildCommand builds the game command with the managed arguments and the stdout capture.
func (g *gameRun) buildCommand() error {
	o := g.o
	exe, waylith := executable(o)
	args := []string{"-savedatafolder=" + o.DataDir}
	if waylith {
		// -NoCrashDialog: 1.7 also asks about an old graphics driver before it loads anything and
		// waits for an answer nobody can give; a run's new data folder forgets the player's "Ignore".
		args = append(args, "-NoFileLog", "-NoCrashDialog")
	} else {
		args = append(args, "-logfile", g.logPath, "-popupwindow")
	}
	if o.Map {
		args = append(args, "quicktest")
	}
	if o.Probe {
		args = append(args, ProbeQuit)
	}
	args = append(args, o.ExtraArgs...)
	cmd := exec.Command(exe, args...)
	cmd.Dir = o.GameRoot
	detach(cmd)
	if waylith {
		if err := utf8Console(cmd, o.RunDir); err != nil {
			return err
		}
		if err := keepCrashFolder(cmd, o.RunDir); err != nil {
			return err
		}
	}
	// Bound output draining if a child inherits the capture pipe.
	cmd.WaitDelay = time.Second
	cmd.Stdout, cmd.Stderr = g.stdout, g.stdout
	g.exe, g.args, g.waylith, g.cmd = exe, args, waylith, cmd
	return nil
}

// attachLog tees 1.7's console into Player.log, or closes the log file for Unity to write itself.
func (g *gameRun) attachLog() error {
	if g.waylith {
		var err error
		g.console, err = newConsoleLog(g.logFile, g.o.GameVersion, g.launch)
		if err != nil {
			return err
		}
		output := io.MultiWriter(g.stdout, g.console)
		g.cmd.Stdout, g.cmd.Stderr = output, output
		return nil
	}
	// Unity opens its own log handle; do not keep a competing writer open.
	err := g.logFile.Close()
	g.logFile = nil
	return err
}

// saveResult fills the timing, phase and last line and writes result.json.
func (g *gameRun) saveResult() error {
	result, tail := g.result, &g.tail
	g.readRefused() // a game that quit by itself was last looked at up to half a second before
	end := g.o.Now()
	result.TotalSeconds = end.Sub(g.launch).Seconds()
	result.Phase = "loading"
	switch {
	case !tail.saveAt.IsZero():
		result.Phase = "save"
	case !tail.newAt.IsZero():
		result.Phase = "new"
	case !g.menuSeen.IsZero():
		result.Phase = "menu"
	}
	marker := tail.newAt
	if g.o.Save != "" {
		marker = tail.saveAt
	}
	if !marker.IsZero() {
		result.MapSeconds = end.Sub(marker).Seconds()
	}
	if result.Status == "timeout" || result.Status == "exited" || result.Status == "crashed" {
		result.LastLine = tail.last
	}
	g.noteStall(end, result.Status == "timeout")
	if g.stall >= StallMin {
		result.StallSeconds = g.stall.Round(time.Second).Seconds()
	}
	result.CPUGPU = tail.cpuGPU
	b, err := json.MarshalIndent(result, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(g.o.RunDir, "result.json"), append(b, '\n'), 0o644)
	}
	return err
}

// sample records the game's peak memory so far.
func (g *gameRun) sample() {
	g.result.PeakMemoryMB = max(g.result.PeakMemoryMB, peakMemoryMB(g.proc.Pid()))
}

// finish flushes the console log and records the exit code of a reaped game.
func (g *gameRun) finish(waitErr error) error {
	if g.console != nil {
		waitErr = errors.Join(waitErr, g.console.flush())
	}
	if g.proc.Exited() {
		code := g.proc.ExitCode()
		g.result.ExitCode = &code
	}
	return waitErr
}

// stop kills and reaps the game.
func (g *gameRun) stop() error {
	g.sample()
	killErr := g.proc.Kill()
	waitErr := <-g.done
	// A game that quit by itself (a probe quits after its last line) may be reaped by
	// the wait goroutine first. Kill then fails with ErrProcessDone or, on Windows,
	// where Wait releases the handle, EINVAL ("invalid argument"); neither is an error
	// of the run.
	if g.proc.Exited() && (errors.Is(killErr, os.ErrProcessDone) || errors.Is(killErr, syscall.EINVAL)) {
		killErr = nil
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		waitErr = nil
	}
	// Never suppress a permission error without a confirmed process exit.
	if waitErr == nil && g.proc.Exited() && terminateAfterExit(killErr) {
		killErr = nil
	}
	return errors.Join(killErr, g.finish(waitErr))
}

// seeMenu notes when this run wrote Knowledge.xml (in every mode, for Phase).
func (g *gameRun) seeMenu(now time.Time) error {
	if !g.menuSeen.IsZero() {
		return nil
	}
	st, err := os.Stat(g.knowledge)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && !st.IsDir() && !st.ModTime().Before(g.launch) {
		g.menuSeen = now
	}
	return nil
}

// StallMin: a quiet log this long counts as a stall. Loading logs every few seconds; an
// unfocused window without runInBackground stops it until someone clicks the window.
const StallMin = 60 * time.Second

// noteStall keeps the longest time the log has not grown while the game loads (until the
// menu, new-game or load marker); final counts the quiet up to now whatever the phase.
func (g *gameRun) noteStall(now time.Time, final bool) {
	t := &g.tail
	if !final && (!t.newAt.IsZero() || !t.saveAt.IsZero() || !g.menuSeen.IsZero()) {
		return
	}
	since := t.lastWrite
	if since.Before(g.launch) {
		since = g.launch
	}
	if q := now.Sub(since); q > g.stall {
		g.stall = q
	}
}

// probeEnded marks the run "probe" once the probe's last line is in the log.
func (g *gameRun) probeEnded(now time.Time) bool {
	if g.probeAt.IsZero() && g.tail.probeEnd != "" {
		g.probeAt = now
		g.result.Status = "probe"
		g.result.LoadSeconds = now.Sub(g.launch).Seconds()
	}
	return !g.probeAt.IsZero()
}

// arrival is the status a quiet map or save, or the first autosave, arrives at.
func (g *gameRun) arrival() string {
	if g.o.Save != "" {
		return "save"
	}
	return "map"
}

// wait polls the log until the run arrives, times out, is cancelled or the game exits.
func (g *gameRun) wait(ctx context.Context) error {
	g.result.Status = "timeout"
	deadline := time.NewTimer(g.o.Timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), g.stopAndRead())
		case err := <-g.done:
			err = g.exited(err)
			return errors.Join(ctx.Err(), err)
		case <-deadline.C:
			g.ask("timeout", false, 10*time.Second) // the screen the game was stuck on
			return errors.Join(ctx.Err(), g.stopAndRead())
		case <-ticker.C:
			g.sample()
			now := g.o.Now()
			if err := errors.Join(g.tail.read(g.logPath, now), g.seeMenu(now)); err != nil {
				return errors.Join(err, g.stop())
			}
			g.noteStall(now, false)
			g.tellPhase(now)
			if g.tail.crashed {
				// The game shows its crash dialog and waits for a click, which a hidden run
				// never gets: stop it now (20 §2).
				g.result.Status, g.result.CrashReport = "crashed", g.tail.crashReport
				return errors.Join(ctx.Err(), g.stopAndRead())
			}
			if !g.checkOffline() {
				g.result.Status = offlineStatus(g.result.Offline)
				return errors.Join(ctx.Err(), g.stopAndRead())
			}
			if g.o.Watch != nil {
				if why := g.o.Watch(); why != "" {
					g.result.Status = why
					return errors.Join(ctx.Err(), g.stopAndRead())
				}
			}
			arrived, err := g.arrived(now)
			if err != nil {
				return errors.Join(err, g.stop())
			}
			if arrived {
				g.ask(g.result.Status, g.o.SelfCheck, 30*time.Second)
				if g.o.keep && g.result.Status == "menu" && ctx.Err() == nil {
					g.kept = true
					return nil
				}
				return errors.Join(ctx.Err(), g.stop())
			}
		}
	}
}

// tellPhase tells OnPhase how far a save run is at now (Options.OnPhase).
func (g *gameRun) tellPhase(now time.Time) {
	if g.o.Save == "" || g.tail.saveAt.IsZero() {
		return
	}
	g.tell(1, PhaseLoading)
	if now.Sub(g.tail.lastWrite) >= LoadedQuiet {
		g.tell(2, PhaseLoaded)
	}
}

// tell says phase n (1–3) once; never one before a phase already said (a game that
// exits while loading skips PhaseLoaded).
func (g *gameRun) tell(n int, phase string) {
	if g.o.OnPhase == nil || g.said >= n {
		return
	}
	g.said = n
	g.o.OnPhase(phase)
}

// stopAndRead stops a game that did not arrive and reads what it logged since the last
// sample (up to 500 ms of it), so the last line and phase are the log's at the stop.
func (g *gameRun) stopAndRead() error {
	err := g.stop() // flushes the 1.7 console log before the last read
	now := g.o.Now()
	return errors.Join(err, g.tail.read(g.logPath, now), g.seeMenu(now))
}

// exited reaps a game that ended by itself, reads its last log lines and sets the status.
func (g *gameRun) exited(err error) error {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		err = nil
	}
	err = g.finish(err) // flushes the 1.7 console log before the last read
	now := g.o.Now()
	err = errors.Join(err, g.tail.read(g.logPath, now), g.seeMenu(now))
	g.result.Status = "exited"
	g.tell(3, PhaseExited)
	if g.result.Offline != nil && g.tail.restart {
		// The replacement meets the hook, which stops it before Main (testhook/): wait for its word.
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(g.o.RunDir, "hook-error.txt")); err == nil {
				break
			}
		}
	}
	if g.result.Offline != nil && !g.checkOffline() {
		g.result.Status = offlineStatus(g.result.Offline)
	}
	// A probe quits right after its last line, often before the next sample.
	if g.o.Probe && g.probeEnded(now) {
		g.result.Status = "probe"
	}
	return err
}

// arrived reports whether the run reached its goal at now, setting the status and load time.
func (g *gameRun) arrived(now time.Time) (bool, error) {
	o, result := g.o, g.result
	switch {
	case o.Probe:
		return g.probeEnded(now) && now.Sub(g.probeAt) >= o.Settle, nil
	case o.Ticks > 0:
		done, err := g.played.check(g.saves, g.launch, now)
		if err != nil || !done {
			return false, err
		}
		result.Status, result.TicksReached = g.arrival(), o.Ticks
		result.LoadSeconds = now.Sub(g.launch).Seconds()
		return true, nil
	case o.Map || o.Save != "":
		marker := g.tail.newAt
		if o.Save != "" {
			marker = g.tail.saveAt
		}
		if !marker.IsZero() && now.Sub(g.tail.lastWrite) >= o.MapQuiet {
			result.Status = g.arrival()
			result.LoadSeconds = now.Sub(g.launch).Seconds()
			return true, nil
		}
	default:
		if g.menuAt.IsZero() && !g.menuSeen.IsZero() {
			g.menuAt = now
			result.LoadSeconds = now.Sub(g.launch).Seconds()
		}
		if !o.UntilExit && !g.menuAt.IsZero() && now.Sub(g.menuAt) >= o.Settle {
			result.Status = "menu"
			return true, nil
		}
	}
	return false, nil
}

// restartMarker: 1.7 is about to start a replacement of itself and quit.
const restartMarker = "Launching replacement: "

// crashMarker and crashReportMarker: 1.7 hit an unrecoverable error; it shows a dialog and
// stays alive until someone closes it (VM 2026-12-09, a lavapipe Vulkan failure).
const (
	crashMarker       = " has crashed!"
	crashReportMarker = "Crash report written to: "
)

const (
	mapMarker  = "Initializing new game with mods"
	saveMarker = "Loading game from file "
)

// logTail reads the run's log as it grows, line by line: the game's new-game and load
// markers, the last line, and in a probe run the probe's last line (20 §3).
type logTail struct {
	offset    int64
	lastWrite time.Time
	// newAt, saveAt: when the new-game and save-load markers were first read.
	newAt, saveAt time.Time
	last          string // the last non-empty line, cut to 300 characters
	line          []byte // the unfinished line
	probe         bool
	probeEnd      string // "result" or "exception" once the probe's last line is read
	// restart: 1.7 logged that it launches a replacement of itself (Waylith's RestartManager).
	restart bool
	// crashed: the game logged its crash line; crashReport: the report it names.
	crashed     bool
	crashReport string
	// cpuGPU: the CPU device 1.7 listed as a GPU (cpuGPURe), "" when none.
	cpuGPU string
}

// cpuGPURe is 1.7's line for a Vulkan device of type CPU: "GPU [0] 'llvmpipe (LLVM 20.1.2,
// 256 bits)' (Cpu, Vulkan 1.4.318, …)".
var cpuGPURe = regexp.MustCompile(`GPU \[\d+\] '([^']+)' \(Cpu,`)

// maxLine bounds the unfinished line kept between reads; a longer line is dropped.
const maxLine = 64 << 10

func (t *logTail) marks(l string, now time.Time) {
	if t.newAt.IsZero() && strings.Contains(l, mapMarker) {
		t.newAt = now
	}
	if t.saveAt.IsZero() && strings.Contains(l, saveMarker) && strings.Contains(l, " with mods") {
		t.saveAt = now
	}
}

func (t *logTail) lines(chunk []byte, now time.Time) {
	t.line = append(t.line, chunk...)
	for {
		i := bytes.IndexByte(t.line, '\n')
		if i < 0 {
			break
		}
		l := strings.TrimRight(string(t.line[:i]), "\r")
		t.line = t.line[i+1:]
		t.marks(l, now)
		if strings.Contains(l, restartMarker) {
			t.restart = true
		}
		if strings.Contains(l, crashMarker) {
			t.crashed = true
		}
		if t.cpuGPU == "" && strings.Contains(l, "(Cpu,") {
			if m := cpuGPURe.FindStringSubmatch(l); m != nil {
				t.cpuGPU = m[1]
			}
		}
		if _, path, ok := strings.Cut(l, crashReportMarker); ok && t.crashReport == "" {
			t.crashReport = strings.TrimSpace(path)
		}
		if s := strings.TrimSpace(l); s != "" && !strings.HasPrefix(s, "(Filename: ") {
			if r := []rune(s); len(r) > 300 {
				s = string(r[:297]) + "..."
			}
			t.last = s
		}
		if t.probe && t.probeEnd == "" {
			if text, ok := ProbeLine(l); ok {
				t.probeEnd = ProbeEnd(text)
			}
		}
	}
	if len(t.line) > maxLine {
		t.line = nil
	}
	t.marks(string(t.line), now) // a marker the game has not ended with a newline yet
}

func (t *logTail) read(path string, now time.Time) error {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() < t.offset {
		*t = logTail{probe: t.probe}
	}
	if _, err := f.Seek(t.offset, io.SeekStart); err != nil {
		return err
	}
	buf := make([]byte, 32*1024)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			t.offset += int64(n)
			t.lastWrite = now
			t.lines(buf[:n], now)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// autosave watches the run's Saves folder for the game's first autosave (Autosave-N.rws),
// written once the autosave interval's ticks were played.
type autosave struct {
	size  int64
	since time.Time
}

// autosaveSettle: the autosave's size has not changed for this long, so the game wrote it.
const autosaveSettle = time.Second

func (a *autosave) check(dir string, launch, now time.Time) (bool, error) {
	files, err := filepath.Glob(filepath.Join(dir, "Autosave*.rws"))
	if err != nil {
		return false, err
	}
	var size int64
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && !st.IsDir() && !st.ModTime().Before(launch) && st.Size() > size {
			size = st.Size()
		}
	}
	if size == 0 {
		return false, nil
	}
	if size != a.size {
		a.size, a.since = size, now
		return false, nil
	}
	return now.Sub(a.since) >= autosaveSettle, nil
}

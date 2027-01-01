package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// TestRunOptions selects a plan to run without writing the player's files (20 §2).
type TestRunOptions struct {
	Env, Plan string
	Map       bool
	// Save: a save (a list_saves reference, its name, or a .rws path) to load instead of
	// the main menu; the run plays Ticks (default 4000) after the load (20 §2).
	Save string
	// Without: packageIds left out of Plan on purpose, which the save may use (19 §10.1).
	Without []string
	// Ticks: in a map or save run, play this many ticks, then stop (20 §2).
	Ticks int
	// Probe: a probe Mod folder to add to the tested list (map mode implied, 20 §3);
	// ProbeAfter or ProbeBefore name the packageId it goes next to (default: last).
	Probe, ProbeAfter, ProbeBefore string
	Timeout, Settle                time.Duration
	Progress                       func(string)
	// Visible: show a 1.7 game's window; by default it runs on a hidden desktop (20 §2).
	Visible bool
	// Online: run a 1.7 game as before, which may connect to Steam, instead of offline (20 §2).
	Online bool
	// GameArgs: more command-line arguments for the game, such as Archo Monitor's lag
	// analysis switch (19 §10); gametest refuses those it manages itself.
	GameArgs []string
	// AfterLoad: with no Timeout, the time the run may take once the save is loaded, in
	// place of its Ticks' share of the limit (the lag analysis: Monitor quits the game).
	AfterLoad time.Duration
	// OnPhase hears a save run's phases as they happen (gametest.Options.OnPhase).
	OnPhase func(string)
	// recording: the run opens every Mod's settings window and ends when the game quits; its
	// log is not attributed or compared (settingsrecord.go).
	recording *recordingRun
	// Resident: run on the Game Config's resident session instead of starting the game (20 §2).
	Resident bool
}

type TestRunMissing struct {
	PackageID string `json:"package_id"`
	Name      string `json:"name"`
	Reason    string `json:"reason,omitempty"` // why it could not be linked for the run
}

type TestRunCluster struct {
	key        string
	Class      string   `json:"class"`
	Message    string   `json:"message"`
	Count      int      `json:"count"`
	Mods       []string `json:"mods"`
	Confidence string   `json:"confidence"`
	Delta      string   `json:"delta,omitempty"`  // against the previous run: new / present
	Before     string   `json:"before,omitempty"` // in the player's log: present / absent
	// Note: "common kind, no source found: …" for a cluster no mod is named for whose kind is in more
	// than 5% of public logs (patterns.CommonUnattributed, 06 §8).
	Note string `json:"note,omitempty"`
	// Consequences: clusters that follow from this one's failed def file, folded into it and
	// not listed (06 §3); they still count in counts and clusters_total.
	Consequences int `json:"consequences,omitempty"`
	// Folded: in the --json and text reports, the clusters this entry stands for (FoldClusters):
	// Count is their sum, Examples their first messages, ModClusters how many name each of Mods.
	Folded      int      `json:"folded,omitempty"`
	Examples    []string `json:"examples,omitempty"`
	ModClusters []int    `json:"mod_clusters,omitempty"`
}

type TestRunReport struct {
	Links        []*GameLink `json:"links,omitempty"`
	Env          string      `json:"env"`
	Plan         string      `json:"plan"`
	GameVersion  string      `json:"game_version"`
	Status       string      `json:"status"`
	LoadSeconds  float64     `json:"load_seconds"`
	TotalSeconds float64     `json:"total_seconds"`
	PeakMemoryMB int64       `json:"peak_memory_mb"`
	// TimeoutSeconds: the time limit the run had (testRunTimeout when none was given).
	TimeoutSeconds float64 `json:"timeout_seconds"`
	// NotTested: why this run is no test of the plan (incomplete, timeout, exited), as the
	// sentence the text report starts with; "" when it reached its target with every Mod.
	NotTested string `json:"not_tested,omitempty"`
	// Phase: the furthest boundary the game reached: loading, menu, new or save.
	Phase string `json:"phase,omitempty"`
	// MapSeconds: from the new-game marker (the load marker in a save run) to the stop.
	MapSeconds float64 `json:"map_seconds,omitempty"`
	// Ticks: the ticks asked for; TicksReached: the same once the first autosave showed them
	// played; TicksEstimated: at most map_seconds × 60 (normal speed, including map
	// generation), or TicksReached.
	Ticks          int    `json:"ticks,omitempty"`
	TicksReached   int    `json:"ticks_reached,omitempty"`
	TicksEstimated int    `json:"ticks_estimated,omitempty"`
	LastLogLine    string `json:"last_log_line,omitempty"` // a run that did not arrive: the log's last line
	// Stalled: the hint for a log that did not grow for a minute or more while the game
	// loaded, or until a timeout (gametest StallSeconds): "the log did not grow for N s; the
	// game window may have been paused".
	Stalled string `json:"stalled,omitempty"`
	// Playing: at a timeout the map (new or loaded) was up and the game answered the test
	// hook from its main loop as playing it: neither stuck nor paused, whatever its log did.
	Playing bool `json:"playing,omitempty"`
	// CPUGPU: the CPU device the game drew with (gametest CPUGPU), "" on a graphics card.
	CPUGPU string `json:"cpu_gpu,omitempty"`
	// Save: the save a save run loaded, and how its Mods differ from the plan (testRunSave).
	Save      *TestRunSave     `json:"save,omitempty"`
	Requested int              `json:"requested"`
	Missing   []TestRunMissing `json:"missing"`
	Linked    []string         `json:"linked,omitempty"` // Mods/ links made for this run and removed after it
	// Hidden: Mods/ entries with a linked Mod's packageId, moved aside for the run and back after it.
	Hidden []string `json:"hidden,omitempty"`
	// Loaded: the folder the game took for each plan Mod outside Data/ (up to 30; links of
	// this run first), and how that is known; LoadedTotal counts them all.
	Loaded        []TestRunLoaded  `json:"loaded,omitempty"`
	LoadedTotal   int              `json:"loaded_total,omitempty"`
	RunDir        string           `json:"run_dir"`
	LogPath       string           `json:"log_path"`
	Args          []string         `json:"args,omitempty"` // saved in report.json (map mode of a baseline); not in --json output
	Attribution   string           `json:"attribution"`
	AnalysisError string           `json:"analysis_error,omitempty"` // attributed without a fresh analysis
	Counts        map[string]int   `json:"counts"`                   // clusters per class, before the limit
	Clusters      []TestRunCluster `json:"clusters"`
	// SteamErrors: the errors that are a refused Steam call themselves (evidence.offline.
	// steam_refused): this run's doing, so in no count and no comparison (20 §2).
	SteamErrors []TestRunCluster `json:"steam_errors,omitempty"`
	// Info: the informational clusters (mod reports, other, known noise), one line each with
	// before, so an agent need not reread the log for them (MCP review round 2 P24).
	Info          []TestRunCluster  `json:"info,omitempty"`
	ClustersTotal int               `json:"clusters_total"`
	PlayerLog     *TestRunPlayerLog `json:"player_log,omitempty"`
	Fixed         []TestRunCluster  `json:"fixed,omitempty"`
	Baseline      *TestRunBaseline  `json:"baseline,omitempty"`
	Gone          []TestRunCluster  `json:"gone,omitempty"`
	Probe         *TestRunProbe     `json:"probe,omitempty"` // a probe run's lines and result (20 §3)
	// SelfCheck: an offline map run's cost-list and recipe self-checks, new against no Mods.
	SelfCheck *TestRunSelfCheck `json:"self_check,omitempty"`
	// Evidence: offline and hidden or not, the steps, screenshots and a log digest (20 §2).
	Evidence *TestRunEvidence `json:"evidence,omitempty"`
	// Textures: what an offline run copied from the player's texture cache first (20 §2).
	Textures *TestRunTextures `json:"textures,omitempty"`
	// Resident: the run used a resident session's running game (20 §2).
	Resident *TestRunResident `json:"resident,omitempty"`
	// StoppedSessions: the resident sessions a cold run stopped first, one line each (20 §2).
	StoppedSessions []string `json:"stopped_sessions,omitempty"`
	clusterKeys     []string
	// patchKeys: each patch-failed cluster's patchMatchKey, by its key (comparePlayerLog)
	patchKeys map[string]string
	// playerClusters: the player's log's error clusters by key, attributed (comparePlayerLog)
	playerClusters map[string]TestRunCluster
}

// Success is the CLI/MCP outcome: the target was reached without error clusters. A probe
// run's target is its RESULT line (20 §3).
func (r *TestRunReport) Success() bool {
	if !r.reached() || (r.Status == "probe" && (r.Probe == nil || r.Probe.Outcome != "result")) {
		return false
	}
	for class, n := range r.Counts {
		if n > 0 && !logs.Informational(class) {
			return false
		}
	}
	return r.SelfCheck == nil || r.SelfCheck.NewTotal == 0
}

// reached: the run got to its target with every plan Mod loaded: the menu, a quiet map
// or save, the asked ticks, or a probe's last line.
func (r *TestRunReport) reached() bool {
	return r.Status == "menu" || r.Status == "map" || r.Status == "save" || r.Status == "probe"
}

// TestRun starts the executable directly, including for a Steam-launch environment.
// The current plan and the player's config, saves and logs are left alone (20 §2).
func (a *App) TestRun(ctx context.Context, o TestRunOptions) (_ *TestRunReport, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := checkTestRunOptions(o); err != nil {
		return nil, err
	}
	if err := a.testRunDisplay(); err != nil {
		return nil, err
	}
	prevEnv := a.EnvName
	if o.Env != "" {
		a.EnvName = o.Env
		defer func() { a.EnvName = prevEnv }()
	}
	if o.Resident {
		return a.testRunResident(ctx, o)
	}
	stopped, err := a.coldRunStopsResidents(o)
	if err != nil {
		return nil, err
	}
	unlock, err := a.lockLaunch()
	if err != nil {
		return nil, err
	}
	locked := true
	clearBusy := func() {}
	release := func() {
		if locked {
			locked = false
			clearBusy()
			unlock()
		}
	}
	defer release()
	st, err := a.testRunState(o)
	if err != nil {
		return nil, err
	}
	e := st.Ix.Env
	c := &testRunSetup{st: st, o: o, stopped: stopped}
	if o.Save != "" {
		if c.save, err = a.testRunSave(st, o.Save, o.Without...); err != nil {
			return nil, err
		}
		if c.o.Ticks == 0 {
			c.o.Ticks = testRunSaveTicks
		}
	}
	// Only an unfinished operation in RimArcho's own link record stops a run. A link whose
	// target is gone is taken out of Mods/ first, ignored or not, as the game would not start
	// with it (09 §3); the report lists it, and an unreadable one unless the player ignored it.
	// An offline run (1.7) neither reads nor writes the game's Mods/ (testrun_offline.go).
	c.offline = waylithGame(e) && !o.Online
	c.hidden = hiddenRun(o, waylithGame(e), a.testRunGOOS())
	if !c.offline {
		cleared, err := a.clearBrokenLinks(st.Ix, false, nil) // a test run has no row of its own: rows stand alone
		if err != nil {
			return nil, err
		}
		if l := cleared.Recovery; l != nil {
			return &TestRunReport{Env: e.Name, Plan: PlanRef(st.Plan), GameVersion: e.GameVersion, Status: "links-blocked", Links: []*GameLink{l}, Counts: map[string]int{}, Clusters: []TestRunCluster{}, StoppedSessions: stopped}, nil
		}
		ignored := a.IgnoredLinks()
		for _, l := range cleared.Out {
			if (l.Action != "keep" || !ignored[l.Code+"|"+env.PathKey(l.Path)]) && !a.droppedPackLink(l) {
				c.links = append(c.links, l)
			}
		}
	}
	base := filepath.Join(a.Home, "tests", e.ID)
	c.data = filepath.Join(base, "userdata")
	c.runs = filepath.Join(base, "runs")
	protected := []string{e.GameRoot, e.UserDataRoot, a.DefaultUserData(e.GameRoot)}
	for _, path := range []string{base, c.data, filepath.Join(c.data, "Config"), c.runs} {
		if err := testRunPath(a.Home, path, protected); err != nil {
			return nil, err
		}
	}
	if o.Progress != nil {
		o.Progress("preparing test data for " + PlanRef(st.Plan))
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return nil, err
	}
	// Links an interrupted run left, then this run's: the plan's Mods the game cannot see.
	if err := a.removeTestLinks(base); err != nil {
		return nil, err
	}
	// After the old links are gone, so a probe linked by an interrupted run is linked anew.
	if c.probe, err = a.checkProbe(st, c.o, c.offline); err != nil {
		return nil, err
	}
	unlink, blocked, err := a.linkTestMods(c, base)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, unlink()) }() // a no-op once removed below
	if err := a.prepareTestData(ctx, c, protected); err != nil {
		return nil, err
	}
	c.missing = testRunMissing(st, blocked)
	c.seen = testRunFolders(st) // while this run's links are there
	if err := os.MkdirAll(c.runs, 0o755); err != nil {
		return nil, err
	}
	if c.runDir, err = newTestRunDir(c.runs, a.Now().UTC()); err != nil {
		return nil, err
	}
	c.mode = testRunMode(c.o.Map || c.probe != nil, c.save)
	c.timeout = c.o.Timeout
	if c.timeout == 0 {
		c.timeout = testRunTimeout(c.runs, c.runDir, c.mode, c.o.Ticks, c.o.AfterLoad)
	}
	// Other processes' calls that need the lock say what holds it until when (14 §1).
	clearBusy = a.markBusy(busyTestRun, fmt.Sprintf("a test run of %s (Game Config %s)", PlanRef(st.Plan), e.Name), time.Now().Add(c.timeout+time.Minute))
	if o.Progress != nil {
		o.Progress(fmt.Sprintf("starting test run; waiting for the game to load (at most %s)", c.timeout))
	}
	a.keepDefaultLogs(e) // a 1.7 test run's exit stub would push out the player's Player.log
	raw, runErr := gametest.Run(ctx, a.testGameOptions(ctx, c, base))
	a.restoreDefaultLogs(e)
	// The game has exited (gametest.Run reaps it): take the links away before anything else.
	unlinkErr := unlink()
	if raw == nil {
		return nil, errors.Join(runErr, unlinkErr)
	}
	// With the links gone the run no longer needs the lock, and the attribution analysis
	// takes it itself (its loadout sync, in the `archo analyze` child or a session):
	// holding it would make that wait out and fail.
	if unlinkErr == nil {
		release()
	}
	r, errs := a.reportTestRun(ctx, c, raw)
	if r != nil {
		r.Links = c.links
	}
	return r, errors.Join(append([]error{runErr, unlinkErr}, errs...)...)
}

// prepareTestData fills the run's data folder: its settings and list, and for an offline run
// the textures the player's game has already encoded (testrun_textures.go).
func (a *App) prepareTestData(ctx context.Context, c *testRunSetup, protected []string) (err error) {
	if err := a.prepareTestConfig(c.st, c.data, protected, c.probe); err != nil {
		return err
	}
	if c.offline {
		if c.textures, err = a.copyTestTextures(ctx, c.st.Ix.Env, c.data, c.off.mods, c.off.add, c.o.Progress); err != nil {
			return err
		}
	}
	if c.probe != nil {
		if err := clearProbeShot(c.data); err != nil {
			return err
		}
	}
	return c.o.recording.prepare(c.data)
}

// linkTestMods makes the links of the run: an offline run's own Mods folder, or the game's
// Mods/ links of the plan's Mods it cannot see (testrunlinks.go). It returns the undo and why
// Mods stay unseen (by instance ID).
func (a *App) linkTestMods(c *testRunSetup, base string) (unlink func() error, blocked map[string]string, err error) {
	st := c.st
	if c.offline {
		if c.off, blocked, err = a.planOffline(st, base, c.probe); err != nil {
			return nil, nil, err
		}
		if unlink, err = a.startOffline(base, c.off); err != nil {
			return nil, nil, err
		}
		st.testOffline = c.off.mods
		c.add = slices.DeleteFunc(slices.Clone(c.off.add), func(l LinkChange) bool { return l.Name == harmonyHelperLink })
		return unlink, blocked, nil
	}
	// Without the Steam client the game lists no subscriptions: Workshop Mods need links
	// too, as on a launch without Steam (09 §3).
	st.testNoSteam = !a.steamRunning()
	mods, add, hide, blocked := a.testRunLinks(st)
	if c.probe != nil && c.probe.link != nil {
		mods = modsDir(st.Ix)
		add = append(add, *c.probe.link)
	}
	unlink, moved, notMoved, err := a.addTestLinks(base, mods, add, hide)
	if err != nil {
		return nil, nil, err
	}
	for id, why := range notMoved {
		blocked[id] = why
	}
	c.add = slices.DeleteFunc(add, func(c LinkChange) bool { return notMoved[c.Mod] != "" })
	c.moved = moved
	return unlink, blocked, nil
}

// testGameOptions are the game's run options; for an offline map run it first gets the
// self-check baseline without Mods (20 §2).
func (a *App) testGameOptions(ctx context.Context, c *testRunSetup, base string) gametest.Options {
	e := c.st.Ix.Env
	savePath := ""
	if c.save != nil {
		savePath = c.save.Path
	}
	o := gametest.Options{
		GameRoot: e.GameRoot, GameVersion: e.GameVersion, DataDir: c.data, RunDir: c.runDir,
		Map: c.o.Map, Save: savePath, Ticks: c.o.Ticks, Probe: c.probe != nil, Timeout: c.timeout, Settle: c.o.Settle, Start: a.TestGameStart,
		Hidden: c.hidden, StartHidden: a.TestGameStartHidden, ExtraArgs: c.o.GameArgs, DisplaysOff: a.TestDisplaysOff,
		OnPhase: c.o.OnPhase,
	}
	if rec := c.o.recording; rec != nil {
		o.UntilExit, o.Watch, o.Language = true, rec.watch, gameLanguage(e.UserDataRoot)
	}
	if !c.offline {
		return o
	}
	o.Offline = &gametest.Offline{Mods: c.off.mods, Harmony: c.off.harmony}
	if c.mode == "map" && c.probe == nil {
		o.SelfCheck = true
		if c.o.Progress != nil {
			c.o.Progress("self-check baseline: the game's own issues without Mods (once per game build)")
		}
		c.baseline, c.baselineErr = a.selfCheckBaseline(ctx, c.st, base, c.off, c.hidden)
	}
	return o
}

// checkTestRunOptions refuses negative durations and options that do not go together.
// testRunDisplay refuses a run on Linux with no desktop to draw on (over ssh, no DISPLAY or
// WAYLAND_DISPLAY): the game would start, crash at once with "No display to connect to" and
// the report would blame no Mod (regression 2026-12-11 L1 bug 5).
func (a *App) testRunDisplay() error {
	if a.testRunGOOS() != "linux" || os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" {
		return nil
	}
	return errors.New("a test run starts the game, which needs a graphical desktop, and none was found (DISPLAY and WAYLAND_DISPLAY are not set); run it in the desktop session, or set DISPLAY to its display")
}

func checkTestRunOptions(o TestRunOptions) error {
	if o.Timeout < 0 || o.Settle < 0 || o.Ticks < 0 {
		return fmt.Errorf("test run: durations and ticks must not be negative")
	}
	switch {
	case o.Save != "" && (o.Map || o.Probe != ""):
		return fmt.Errorf("test run: a save run loads the save; give a save or a map/probe, not both")
	case o.Ticks > 0 && o.Probe != "":
		return fmt.Errorf("test run: a probe run ends at the probe's RESULT line; ticks do not apply")
	case o.Ticks > 0 && !o.Map && o.Save == "":
		return fmt.Errorf("test run: ticks need a map or a save run")
	}
	return nil
}

// testRunState checks that the game can be started and returns the loadout of the plan to
// test: the current one or o.Plan.
func (a *App) testRunState(o TestRunOptions) (*LoadoutState, error) {
	if err := a.checkLaunchArgs(); err != nil {
		return nil, err
	}
	if err := a.checkNoGame(); err != nil {
		return nil, err
	}
	effective, err := a.Env()
	if err != nil {
		return nil, err
	}
	if err := a.recoverInstallationTestLinks(env.ModsDir(effective.GameRoot), false); err != nil {
		return nil, err
	}
	st, err := a.Loadout()
	if err != nil {
		return nil, err
	}
	if o.Plan != "" {
		p, err := a.FindPlan(o.Plan)
		if err != nil {
			return nil, err
		}
		if st, err = a.PlanState(st, p); err != nil {
			return nil, err
		}
	}
	if st.Plan == nil {
		return nil, fmt.Errorf("test run: no current plan (archo plan list)")
	}
	e := st.Ix.Env
	if (a.Detect.GOOS == "linux" || a.Detect.GOOS == "" && runtime.GOOS == "linux") && env.IsProtonGame(e.GameRoot) {
		return nil, fmt.Errorf("test run: Proton games do not support isolated saves yet; use a native Linux game for test runs")
	}
	return st, nil
}

// newTestRunDir makes the run's folder under runs, named for stamp, without replacing an
// earlier run in the same second.
func newTestRunDir(runs string, stamp time.Time) (string, error) {
	for {
		runDir := filepath.Join(runs, stamp.Format("20060102-150405"))
		if err := os.Mkdir(runDir, 0o755); os.IsExist(err) {
			stamp = stamp.Add(time.Second)
			continue
		} else if err != nil {
			return "", err
		}
		return runDir, nil
	}
}

// testRunSetup is what a test run prepared before starting the game, which its report needs.
type testRunSetup struct {
	st      *LoadoutState
	o       TestRunOptions // with a save run's default ticks
	save    *TestRunSave
	links   []*GameLink // broken links in Mods/ the run went past (09 §2)
	probe   *probeSetup
	data    string // the run's user data folder
	runs    string
	runDir  string
	mode    string
	timeout time.Duration
	missing []TestRunMissing
	add     []LinkChange
	moved   []string // Mods/ entries moved aside for the run
	seen    map[string]string
	// offline: a 1.7 run kept off Steam, with its Mods folder (off); hidden: on its own desktop.
	offline, hidden bool
	off             *offlineSetup
	baseline        map[string]bool // the self-check issues without Mods
	baselineErr     error
	textures        *TestRunTextures
	stopped         []string // the resident sessions stopped before this run (20 §2)
}

// reportTestRun builds, attributes and saves the report of a run whose game has exited, and
// prunes old runs. The errors are the probe's, the log analysis's, saving's and pruning's.
func (a *App) reportTestRun(ctx context.Context, c *testRunSetup, raw *gametest.Result) (*TestRunReport, []error) {
	st, e := c.st, c.st.Ix.Env
	r := &TestRunReport{
		Env: e.Name, Plan: PlanRef(st.Plan), GameVersion: e.GameVersion, Status: raw.Status,
		LoadSeconds: raw.LoadSeconds, TotalSeconds: raw.TotalSeconds, PeakMemoryMB: raw.PeakMemoryMB,
		TimeoutSeconds: c.timeout.Seconds(), Phase: raw.Phase, MapSeconds: raw.MapSeconds, Ticks: c.o.Ticks,
		TicksReached: raw.TicksReached, LastLogLine: raw.LastLine, Save: c.save,
		Requested: len(st.List), Missing: c.missing, Linked: linkNames(c.add), Hidden: c.moved, RunDir: c.runDir, LogPath: raw.LogPath,
		Args: raw.Args, Attribution: "tested-plan", Counts: map[string]int{}, Clusters: []TestRunCluster{},
		StoppedSessions: c.stopped, Textures: c.textures,
	}
	nameSteamRefused(st, raw.Offline)
	r.Evidence = &TestRunEvidence{Window: "visible", Offline: raw.Offline}
	switch {
	case !waylithGame(e):
		r.Evidence.OfflineNote = "Steam allowed (RimWorld 1.6 cannot use the .NET test hook)"
		r.Evidence.WindowNote = "1.6 runs keep a visible window"
	case !c.offline:
		r.Evidence.OfflineNote = "Steam allowed (--online)"
	}
	if waylithGame(e) && !c.hidden {
		r.Evidence.WindowNote = "visible: --visible"
		if a.testRunGOOS() != "windows" {
			r.Evidence.WindowNote = "a hidden desktop needs Windows"
		}
	}
	if raw.SelfCheck != nil || (c.offline && c.mode == "map" && c.probe == nil) {
		r.SelfCheck = newSelfIssues(st, raw.SelfCheck, c.baseline, c.baselineErr)
	}
	if c.mode != "menu" && r.MapSeconds > 0 {
		r.TicksEstimated = int(r.MapSeconds * 60)
	}
	if r.TicksReached > 0 {
		r.TicksEstimated = r.TicksReached
	}
	a.testRunLoaded(st, r, c.seen, c.data)
	testRunStall(r, raw)
	r.NotTested = testRunNotTested(r, c.mode)
	var probeErr error
	if c.probe != nil {
		r.Probe = c.probe.report
		probeErr = finishProbe(r.Probe, raw.LogPath, c.data, c.runDir)
	}
	if c.o.recording != nil {
		r.NotTested = ""
		return r, []error{saveTestReport(c, r)}
	}
	// Attribution reads assembly types and Harmony IDs from the analysis (06 §2); a
	// test run is often the first command in a fresh environment. After the game exits,
	// so the measured load is not slowed by it.
	if err := a.ensureTestAnalysis(ctx, st, c.o.Progress); err != nil {
		r.AnalysisError = err.Error()
	}
	if c.o.Progress != nil {
		c.o.Progress("analysing test log")
	}
	analysisErr := a.testRunLog(st, r)
	if c.o.Progress != nil {
		c.o.Progress("comparing with the player's log")
	}
	a.comparePlayerLog(st, r)
	compareTestRun(r)
	testRunEvidence(r, raw, c)
	return r, []error{probeErr, analysisErr, saveTestReport(c, r)}
}

// saveTestReport writes the run's report.json and prunes old runs.
func saveTestReport(c *testRunSetup, r *TestRunReport) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(c.runDir, "report.json"), append(b, '\n'), 0o644)
	}
	return errors.Join(err, pruneTestRuns(c.runs, c.runDir))
}

func (a *App) prepareTestConfig(st *LoadoutState, data string, protected []string, probe *probeSetup) error {
	cfg := filepath.Join(data, "Config")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		return err
	}
	if root := st.Ix.Env.UserDataRoot; root != "" {
		files, err := os.ReadDir(filepath.Join(root, "Config"))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		for _, f := range files {
			if f.IsDir() || !strings.EqualFold(filepath.Ext(f.Name()), ".xml") ||
				strings.EqualFold(f.Name(), "ModsConfig.xml") || strings.EqualFold(f.Name(), "Knowledge.xml") || gametest.PreferenceFile(f.Name()) {
				continue
			}
			dst := filepath.Join(cfg, f.Name())
			if err := testRunPath(data, dst, protected); err != nil {
				return err
			}
			b, err := os.ReadFile(filepath.Join(root, "Config", f.Name()))
			if err != nil {
				return err
			}
			if err := os.WriteFile(dst, b, 0o644); err != nil {
				return err
			}
		}
		// Settings follow the Mod (09 §3): what a launch would copy, written here only.
		job := a.listSettings(st, testRunSeen(st), filepath.Join(root, "Config"))
		job.write = cfg
		for _, c := range carryModSettings(job, func(path string) error { return testRunPath(data, path, protected) }) {
			if c.Err != "" {
				return fmt.Errorf("test run: copying %s's settings: %s", c.Mod, c.Err)
			}
		}
	}
	var known []string
	for _, m := range st.Ix.Mods {
		if m.Kind == source.Official && m.PackageID != "ludeon.rimworld" && m.Status == identity.Live {
			known = append(known, m.PackageID)
		}
	}
	tokens := probe.probeTokens(testRunTokens(st))
	if st.testOffline != "" {
		tokens = offlineTokens(st, tokens)
	}
	b, err := loadout.Render(nil, st.Ix.Env.GameVersion, tokens, known)
	if err != nil {
		return err
	}
	path := filepath.Join(cfg, "ModsConfig.xml")
	if err := testRunPath(data, path, protected); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// shortMessage is a message's first line cut to 100 characters, for the lists whose entries
// only identify a cluster (info, fixed, gone; MCP review round 2 P9).
func shortMessage(msg string) string {
	s := firstLine(msg)
	if r := []rune(s); len(r) > 100 {
		s = string(r[:97]) + "..."
	}
	return s
}

func linkNames(cs []LinkChange) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Name)
	}
	slices.Sort(out)
	return out
}

// testRunMissing lists the plan's Mods this run's game cannot see, after its links are made.
func testRunMissing(st *LoadoutState, blocked map[string]string) []TestRunMissing {
	seen := testRunSeen(st)
	missing := []TestRunMissing{}
	for _, entry := range st.List {
		m := st.Ix.ByID[entry.Instance]
		if m == nil {
			missing = append(missing, TestRunMissing{PackageID: entry.Missing, Name: entry.Missing})
			continue
		}
		if m.Kind != source.Official && seen[m.ID] == "" {
			missing = append(missing, TestRunMissing{PackageID: m.PackageID, Name: m.DisplayName(), Reason: blocked[m.ID]})
		}
	}
	return missing
}

// testRunSeen maps each listed Mod a test run's game sees to the folder it sees it under.
// It is the Mod's folder in Data/, Mods/ or the Workshop (only while Steam runs), or the
// name of a link in Mods/ to it (including the links a test run makes, 20 §2).
func testRunSeen(st *LoadoutState) map[string]string {
	parents, linked := map[string]bool{}, map[string]string{}
	roots := []string{env.DataDir(st.Ix.Env.GameRoot), env.ModsDir(st.Ix.Env.GameRoot)}
	for _, s := range st.Ix.Sources {
		if s.Kind == source.Workshop && s.Status != source.StatusRetired && !st.testNoSteam {
			roots = append(roots, s.Root)
		}
	}
	modsDir := env.ModsDir(st.Ix.Env.GameRoot)
	if st.testOffline != "" { // an offline game sees Data/ and its own Mods folder only
		roots, modsDir = roots[:1], st.testOffline
	}
	for _, root := range roots {
		if real, err := source.RealPath(root); err == nil {
			parents[env.PathKey(real)] = true
		}
	}
	files, _ := os.ReadDir(modsDir)
	for _, f := range files {
		path := filepath.Join(modsDir, f.Name())
		if !source.IsLink(path) {
			continue
		}
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			if real, err := source.RealPath(path); err == nil {
				linked[env.PathKey(real)] = f.Name()
			}
		}
	}
	seen := map[string]string{}
	for _, entry := range st.List {
		m := st.Ix.ByID[entry.Instance]
		if m == nil || m.Kind == source.Official {
			continue
		}
		real, err := source.RealPath(st.Ix.ModDir(m))
		if err != nil {
			continue
		}
		if parents[env.PathKey(filepath.Dir(real))] {
			seen[m.ID] = filepath.Base(real)
		} else if name := linked[env.PathKey(real)]; name != "" {
			seen[m.ID] = name
		}
	}
	return seen
}

func (a *App) testRunLog(st *LoadoutState, r *TestRunReport) error {
	fi, err := os.Stat(r.LogPath)
	if err != nil {
		return err
	}
	lf, _, err := readLog(r.LogPath, fi.Size())
	if err != nil {
		return err
	}
	// logState can reload the current plan; this run always uses the tested list.
	copy := *st
	copy.MM = env.MajorMinor(st.Ix.Env.GameVersion)
	prevMM := a.Store.MM
	defer func() { a.Store.MM = prevMM }()
	a.Store.MM = copy.GameMM()
	fails, err := readLogFailures(r.LogPath, fi.Size())
	if err != nil {
		return err
	}
	rep := &LogReport{Path: r.LogPath, Version: lf.Version, Lines: lf.Lines}
	if err := a.attribute(&copy, rep, lf, fails, nil, nil); err != nil {
		return err
	}
	refused := r.steamRefused()
	rep.Clusters = slices.DeleteFunc(rep.Clusters, func(lc *LogCluster) bool {
		if !steamRefusedError(lc) {
			return false
		}
		if len(r.SteamErrors) < testRunListLimit {
			r.SteamErrors = append(r.SteamErrors, TestRunCluster{key: lc.Key, Class: lc.Class, Message: firstLine(lc.First.Message), Count: lc.Count, Mods: testRunMods(st, lc), Confidence: lc.Confidence})
		}
		return true
	})
	listed := testRunListed(rep.Clusters)
	for _, lc := range rep.Clusters {
		class := lc.Class
		settings := gametest.SettingsError(lc.First)
		if settings {
			class = gametest.ClassSettings
		}
		// A probe's own messages are in probe.lines; as mod reports they would only repeat them (20 §3).
		if r.Probe != nil && logs.Informational(class) && strings.HasPrefix(lc.First.Message, "[Probe] ") {
			continue
		}
		r.Counts[class]++
		if logs.Informational(class) {
			if len(r.Info) < testRunListLimit {
				r.Info = append(r.Info, TestRunCluster{key: lc.Key, Class: class, Message: shortMessage(lc.First.Message), Count: lc.Count})
			}
			continue
		}
		r.ClustersTotal++
		r.clusterKeys = append(r.clusterKeys, lc.Key)
		if k := patchMatchKey(class, lc.First.Message); k != "" {
			if r.patchKeys == nil {
				r.patchKeys = map[string]string{}
			}
			r.patchKeys[lc.Key] = k
		}
		if !listed[lc] {
			continue
		}
		mods := []string{}
		confidence := lc.Confidence
		if settings {
			confidence = finding.Certain
		} else {
			mods = testRunMods(st, lc)
		}
		note := ""
		if !settings {
			note = st.Ix.Patterns().CommonUnattributed(class, lc.Template, len(lc.Attr) > 0)
		}
		if slices.Contains(lc.Details, ownArtNote) {
			note = ownArtNote
		} else if class == logs.ClassTexture && !settings {
			note = strings.TrimSuffix(renderingOnlyNote+"; "+note, "; ")
		}
		if n := testRunNote(r, lc); n != "" {
			note = n
		} else if slices.ContainsFunc(mods, func(m string) bool { return slices.Contains(refused, m) }) {
			note = steamAfterNote
		}
		r.Clusters = append(r.Clusters, TestRunCluster{key: lc.Key, Class: class, Message: firstLine(lc.First.Message), Count: lc.Count, Mods: mods, Confidence: confidence, Note: note, Consequences: lc.Consequences})
	}
	return nil
}

// testRunClusterLimit is how many error clusters a test run lists (20 §2).
const testRunClusterLimit = 30

// testRunListed picks the error clusters a test run lists: up to testRunClusterLimit, the
// most severe first (testRunSeverity), the log's order within a rank, so that an exception
// is never left out behind warnings (VM round 1.1.9 V2 bug 6); the listed ones keep the
// log's order. Consequences of another cluster are not listed.
func testRunListed(cs []*LogCluster) map[*LogCluster]bool {
	var errs []*LogCluster
	for _, lc := range cs {
		class := lc.Class
		if gametest.SettingsError(lc.First) {
			class = gametest.ClassSettings
		}
		if logs.Informational(class) || lc.ConsequenceOf != "" {
			continue
		}
		errs = append(errs, lc)
	}
	sev := func(lc *LogCluster) int {
		if gametest.SettingsError(lc.First) {
			return testRunSeverity(gametest.ClassSettings)
		}
		return testRunSeverity(lc.Class)
	}
	slices.SortStableFunc(errs, func(x, y *LogCluster) int { return sev(x) - sev(y) })
	out := map[*LogCluster]bool{}
	for _, lc := range errs[:min(len(errs), testRunClusterLimit)] {
		out[lc] = true
	}
	return out
}

// testRunSeverity ranks a cluster's class for the listed clusters, 0 the most severe: code
// that threw, then errors that break content or saves, then failed patches and settings,
// then rendering.
func testRunSeverity(class string) int {
	switch class {
	case logs.ClassException, logs.ClassHarmony:
		return 0
	case logs.ClassGameError, logs.ClassSave, logs.ClassXMLLoad, logs.ClassXrefMissing:
		return 1
	case logs.ClassPatchFailed, gametest.ClassSettings:
		return 2
	case logs.ClassMaterial, logs.ClassTexture:
		return 4
	}
	return 3
}

// testRunMods names a cluster's candidate mods in attribution order. A mod only named by
// the message or a lower frame (mentioned) is left out: it did not cause the cluster
// (06 §3, MCP eval h8).
func testRunMods(st *LoadoutState, lc *LogCluster) []string {
	mods := []string{}
	for _, at := range lc.Owners() {
		if m := st.Ix.ByID[at.Instance]; m != nil && !slices.Contains(mods, m.DisplayName()) {
			mods = append(mods, m.DisplayName())
		}
	}
	return mods
}

// ensureTestAnalysis brings the tested plan's Def/Patch/Harmony analysis up to date,
// waiting without the MCP bound (14 §1): the test run's report depends on it.
func (a *App) ensureTestAnalysis(ctx context.Context, st *LoadoutState, progress func(string)) error {
	if p := a.analyzing; p != nil { // a background analysis from an earlier call
		select {
		case <-p.done:
		case <-ctx.Done():
			return ctx.Err()
		}
		a.analyzing = nil
	}
	if s, err := a.analysisOf(st, false); err == nil && s.Fresh {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if progress != nil {
		progress("analysing the plan's mods for attribution")
	}
	open, name := a.OpenPlan, a.PlanName
	a.OpenPlan, a.PlanName = st.Plan.ID, ""
	defer func() { a.OpenPlan, a.PlanName = open, name }()
	if a.AnalyzeRunner != nil {
		return a.AnalyzeRunner(a.AnalyzeFrom(st.Ix.Env.Name), progress)
	}
	if a.AnalyzeExe != "" {
		return ChildAnalyzeExe(a.AnalyzeExe, a.Home, st.Ix.Env.Name, st.Plan.Name, "", progress)
	}
	return ChildAnalyze(a.Home, st.Ix.Env.Name, st.Plan.Name, "", progress)
}

func testRunPath(root, path string, protected []string) error {
	root, path = directoryReal(realOrAbs(root)), directoryReal(realOrAbs(path))
	if !source.Within(path, root) {
		return fmt.Errorf("test run: path %q must stay inside %q", path, root)
	}
	for _, dir := range protected {
		if dir != "" && source.Within(path, directoryReal(realOrAbs(dir))) {
			return fmt.Errorf("test run: isolated path %q must be outside %q", path, dir)
		}
	}
	return nil
}

func pruneTestRuns(root, current string) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() || source.IsLink(filepath.Join(root, entry.Name())) {
			continue
		}
		if _, err := time.Parse("20060102-150405", entry.Name()); err == nil {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)
	slices.Reverse(names)
	kept := 1 // The active run is kept even if the clock moved backwards.
	for _, name := range names {
		path := filepath.Join(root, name)
		if path == current {
			continue
		}
		if kept < 10 {
			kept++
			continue
		}
		if err := testRunPath(root, path, nil); err != nil {
			return err
		}
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	}
	return nil
}

// testRunStall fills what a run that did not arrive was doing (20 §2): the CPU device it drew
// with, whether it was playing its map at a timeout, and otherwise the paused-window hint for
// a quiet log. A game that answered the hook from its main loop as Playing was not paused:
// its log is often quiet while it plays (Linux VM round 2026-12-14).
func testRunStall(r *TestRunReport, raw *gametest.Result) {
	r.CPUGPU = raw.CPUGPU
	r.Playing = raw.Status == "timeout" && raw.State == "Playing" && (raw.Phase == "save" || raw.Phase == "new")
	if raw.StallSeconds > 0 && !r.Playing {
		r.Stalled = fmt.Sprintf("the log did not grow for %.0f s; %s", raw.StallSeconds, testRunPausedHint)
	}
}

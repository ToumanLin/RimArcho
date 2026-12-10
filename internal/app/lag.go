package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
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
// (paused, 1x, 3x, and with deep up to six more) take a few minutes; the run's limit is
// this plus twice the last load time, not the ticks' share (20 §2).
const lagAfterLoad = 10 * time.Minute

// lagMetaKey stores the newest analysis of a Game Config.
func lagMetaKey(envID string) string { return "lag:" + envID }

// LagOptions picks the Game Config, the plan and the save; Deep adds method timing.
type LagOptions struct {
	Env, Plan, Save string
	Deep            bool
	Timeout         time.Duration
	Progress        func(string)
}

// LagResult is one analysis: the save, when, the perf record and the test run's status.
type LagResult struct {
	Env       string           `json:"env"`
	EnvID     string           `json:"env_id"`
	Plan      string           `json:"plan"`
	Save      string           `json:"save"`
	At        time.Time        `json:"at"`
	Deep      bool             `json:"deep"`
	RunStatus string           `json:"run_status,omitempty"`
	RunDir    string           `json:"run_dir,omitempty"`
	Perf      *logs.PerfRecord `json:"perf"`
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
	mode := "-archoperf"
	if o.Deep {
		mode = "-archoperf=deep"
	}
	r, runErr := a.TestRun(ctx, TestRunOptions{Plan: o.Plan, Save: o.Save, Ticks: lagTicks, Timeout: o.Timeout,
		Progress: o.Progress, GameArgs: []string{mode}, AfterLoad: lagAfterLoad})
	if r == nil {
		if runErr == nil {
			runErr = errors.New("the test run did not start")
		}
		return nil, runErr
	}
	log := filepath.Join(a.Home, "tests", e.ID, "userdata", "ArchoMonitor.log")
	rec, err := newestPerf(log)
	if (err != nil || rec == nil) && lagRunFailed(r.Status) {
		// The game never got to the save: the run's own reason, not Monitor's version.
		why := r.NotTested
		if why == "" {
			why = "the test run ended " + r.Status
		}
		return nil, errors.Join(fmt.Errorf("the lag analysis did not run: %s (its log: %s)", why, r.LogPath), runErr)
	}
	if err != nil || rec == nil {
		why := "Archo Monitor wrote no analysis"
		if !planHasMonitor(r) {
			why = "Archo Monitor was not in the tested list"
		}
		return nil, errors.Join(fmt.Errorf("%s (needs Archo Monitor %s or later in the list; the run ended %s, its log: %s)", why, LagMonitorMin, r.Status, r.LogPath), runErr, err)
	}
	res := &LagResult{Env: e.Name, EnvID: e.ID, Plan: r.Plan, Save: lagSaveName(r, o.Save, rec), At: a.Now(), Deep: rec.Deep,
		RunStatus: r.Status, RunDir: r.RunDir, Perf: rec}
	if b, err := json.Marshal(res); err == nil {
		_ = a.Store.SetMeta(lagMetaKey(e.ID), string(b))
	}
	return res, nil
}

// LastLag is the newest analysis kept for the Game Config with this id (nil: none).
func (a *App) LastLag(envID string) *LagResult {
	v := a.Store.Meta(lagMetaKey(envID))
	if v == "" {
		return nil
	}
	var r LagResult
	if json.Unmarshal([]byte(v), &r) != nil || r.Perf == nil {
		return nil
	}
	return &r
}

func newestPerf(path string) (*logs.PerfRecord, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	mr, err := logs.ReadMonitorRecords(path, nil)
	if err != nil || mr == nil || len(mr.Perf) == 0 {
		return nil, err
	}
	p := mr.Perf[len(mr.Perf)-1]
	return &p, nil
}

// lagRunFailed: a test run status that means the game never loaded the save, so Archo
// Monitor could not analyse it whatever its version.
func lagRunFailed(status string) bool {
	switch status {
	case "start-failed", "offline-failed", "steam-touched", "timeout", "crashed":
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

// ChildLag runs `archo lag <save> --deep` for envName in a hidden child process, as the
// window runs its other long jobs, and returns its last output line on failure.
func ChildLag(exe, home, envName, save string) error {
	if exe == "" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return err
		}
	}
	args := []string{"lag", save, "--deep"}
	if envName != "" {
		args = append(args, "--env", envName)
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = ChildEnv(home)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		return fmt.Errorf("%s", strings.TrimSpace(lines[len(lines)-1]))
	}
	return nil
}

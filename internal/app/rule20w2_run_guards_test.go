package app_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

const rule20Session = "0123456789ab"

// rule20MonitorLog is an Archo Monitor log of session rule20Session whose settings record
// says the game loaded packageId from folder.
func rule20MonitorLog(packageID, folder string) string {
	return `{"timestamp":"2026-11-03 10:00:00.000","level":"INFO","message":"[Archo Monitor] session ` + rule20Session + `","details":"","count":1,"context":{"session":"` + rule20Session + `","version":"0.13.0","game":"1.6.4633 rev1261"},"source":"archo-monitor","schema":1,"kind":"session"}` + "\n" +
		`{"timestamp":"2026-11-03 10:01:00.000","level":"INFO","message":"[Archo Monitor] settings 1","details":"","count":1,"context":{"settings":[{"packageId":"` + packageID + `","folder":"` + folder + `","class":"LocalMod","file":"Mod_` + folder + `_LocalMod.xml","title":"Local","stored":true}]},"source":"archo-monitor","schema":1,"kind":"settings"}` + "\n"
}

// rule20LocalEnv is a test run fixture whose plan has the Mods/ folder Local (test.local).
func rule20LocalEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := testRunEnv(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Local"), testkit.Sample("test.local", "Local"))
	e.MustRun("scan")
	e.MustRun("enable", "pkg:test.local")
	return e
}

// rule20WithMonitor starts the fake game after writing the run's Archo Monitor log into its
// user data folder.
func rule20WithMonitor(t *testing.T, start func(*exec.Cmd) error, monitor string) func(*exec.Cmd) error {
	return func(cmd *exec.Cmd) error {
		for _, a := range cmd.Args {
			if data, ok := strings.CutPrefix(a, "-savedatafolder="); ok {
				if err := os.WriteFile(filepath.Join(data, "ArchoMonitor.log"), []byte(monitor), 0o644); err != nil {
					t.Error(err)
				}
			}
		}
		return start(cmd)
	}
}

// 20 §2 "What the game loaded": a plan Mod is loaded from: log when the run's Archo Monitor
// settings record names its folder; when Monitor saw it in another folder (not a link to its
// own), it moves to missing with that reason.
func TestRule20LoadedFromMonitorLog(t *testing.T) {
	t.Parallel()
	e := rule20LocalEnv(t)
	marker := "[Archo Monitor] 0.13.0 session " + rule20Session + "\n"
	run := func(folder string) *app.TestRunReport {
		t.Helper()
		e.App.TestGameStart = rule20WithMonitor(t, fakeTestGame(t, "menu", marker), rule20MonitorLog("test.local", folder))
		r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 30 * time.Second, Settle: time.Millisecond})
		if r == nil {
			t.Fatal(err)
		}
		return r
	}
	r := run("Local")
	if len(r.Loaded) != 1 || r.Loaded[0].PackageID != "test.local" || r.Loaded[0].From != "log" || r.Loaded[0].Folder != "Mods/Local" || len(r.Missing) != 0 {
		t.Fatalf("loaded %+v, missing %+v", r.Loaded, r.Missing)
	}
	r = run("Elsewhere")
	if len(r.Loaded) != 0 || len(r.Missing) != 1 || !strings.Contains(r.Missing[0].Reason, "Archo Monitor saw the game load it from the folder Elsewhere") || r.Status != "incomplete" {
		t.Fatalf("status %s, loaded %+v, missing %+v", r.Status, r.Loaded, r.Missing)
	}
}

// rule20RunsDone reports whether a test run of e's environment wrote its result.json.
func rule20RunsDone(e *testkit.Env) bool {
	m, _ := filepath.Glob(filepath.Join(e.Home, "tests", "*", "runs", "*", "result.json"))
	return len(m) > 0
}

// 20 §2 "Analysis before attribution": after the game exits, the test run waits for an
// analysis still running from an earlier call (EnsureAnalysis past AnalyzeWait), with no
// MCP time bound, before it attributes the log.
func TestRule20TestRunWaitsForEarlierAnalysis(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	release := make(chan struct{})
	var calls atomic.Int32
	e.App.AnalyzeRunner = func(*app.App, func(string)) error {
		if calls.Add(1) == 1 {
			<-release
		}
		return nil
	}
	e.App.AnalyzeWait = time.Millisecond
	if _, err := e.App.EnsureAnalysis(nil); !errors.Is(err, app.ErrStillComputing) {
		t.Fatalf("earlier analysis: %v", err)
	}
	analysed := make(chan struct{}, 1)
	progress := func(s string) {
		if s == "analysing test log" {
			analysed <- struct{}{}
		}
	}
	e.App.TestGameStart = fakeTestGame(t, "menu", "")
	done := make(chan *app.TestRunReport, 1)
	go func() {
		r, _ := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 5 * time.Second, Settle: time.Millisecond, Progress: progress})
		done <- r
	}()
	for deadline := time.Now().Add(30 * time.Second); !rule20RunsDone(e); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the game run did not end")
		}
	}
	select {
	case <-analysed:
		t.Fatal("the log was attributed while the earlier analysis still ran")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	r := <-done
	if r == nil || r.AnalysisError != "" || calls.Load() < 1 {
		t.Fatalf("report %+v, calls %d", r, calls.Load())
	}
	select {
	case <-analysed:
	default:
		t.Fatal("the log was not attributed")
	}
}

// rule20LockFree reports whether the launch lock of home can be taken now (one try).
func rule20LockFree(home string) bool {
	tries := 0
	lk, err := app.LockWorkspace(home, func() error {
		if tries++; tries > 1 {
			return errors.New("busy")
		}
		return nil
	})
	if err != nil {
		return false
	}
	lk.Release()
	return true
}

// 20 §2 "Analysis before attribution": the run releases the launch lock once its links are
// removed and before the analysis; while links could not be removed it keeps the lock and the
// analysis fails into analysis_error. A failed analysis still leaves the log attributed with
// what is stored.
func TestRule20LockReleasedBeforeAnalysis(t *testing.T) {
	t.Parallel()
	t.Run("links removed", func(t *testing.T) {
		t.Parallel()
		e := rule20ClashEnv(t)
		free := false
		e.App.AnalyzeRunner = func(*app.App, func(string)) error {
			free = rule20LockFree(e.Home)
			return errors.New("analysis broke")
		}
		e.App.TestGameStart = fakeTestGame(t, "menu", comparisonLog("Boom"))
		r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 5 * time.Second, Settle: time.Millisecond})
		if r == nil {
			t.Fatal(err)
		}
		if !free || r.AnalysisError != "analysis broke" || len(r.Clusters) != 1 || !strings.Contains(r.Clusters[0].Message, "Boom") {
			t.Fatalf("lock free %v, analysis error %q, clusters %+v", free, r.AnalysisError, r.Clusters)
		}
	})
	t.Run("links kept", func(t *testing.T) {
		t.Parallel()
		e := rule20ClashEnv(t)
		e.App.AnalyzeRunner = func(*app.App, func(string)) error {
			if !rule20LockFree(e.Home) {
				return errors.New("busy: the launch lock is held")
			}
			return nil
		}
		start := fakeTestGame(t, "menu", "")
		e.App.TestGameStart = func(cmd *exec.Cmd) error {
			// A new entry takes the moved entry's name: it cannot go back after the run.
			e.WriteMod(filepath.Join(e.Game, "Mods", "ClashCopy"), testkit.Sample("test.new", "New"))
			return start(cmd)
		}
		r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 5 * time.Second, Settle: time.Millisecond})
		if r == nil || err == nil || !strings.Contains(err.Error(), "exists again") {
			t.Fatalf("report %+v, %v", r, err)
		}
		if !strings.Contains(r.AnalysisError, "busy") {
			t.Fatalf("analysis error %q", r.AnalysisError)
		}
	})
}

// 20 §2 "Analysis before attribution" (14 §1 "Busy"): while a test run holds the launch lock,
// another session's analysis uses the stored list, unless it would read a Mods/ entry a test
// run journal has moved aside.
func TestRule20BusyAnalysisUsesStoredList(t *testing.T) {
	t.Parallel()
	e := rule20LocalEnv(t)
	journal := filepath.Join(e.Home, "tests", "rule20-other", "links.json")
	var stored, aside error
	var plan string
	start := fakeTestGame(t, "menu", "")
	e.App.TestGameStart = func(cmd *exec.Cmd) error {
		child, err := e.ChildApp()
		if err != nil {
			return err
		}
		defer child.Close()
		// An outside change: a plain Loadout would import it under the lock.
		e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
		st, err := child.Rule20AnalysisLoadout()
		stored = err
		if st != nil && st.Plan != nil {
			plan = st.Plan.Name
		}
		e.WriteFile(journal, fmt.Sprintf(`{"mods":%q,"links":[],"hidden":[{"name":"Local","to":%q}]}`, filepath.Join(e.Game, "Mods"), filepath.Join(e.Root, "aside", "Local")))
		_, aside = child.Rule20AnalysisLoadout()
		os.Remove(journal)
		return start(cmd)
	}
	if r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 5 * time.Second, Settle: time.Millisecond}); r == nil {
		t.Fatal(err)
	}
	if stored != nil || plan == "" {
		t.Fatalf("stored list: %q, %v", plan, stored)
	}
	if aside == nil || !strings.Contains(aside.Error(), "Mods/Local, which the test run moved aside") {
		t.Fatalf("moved-aside entry: %v", aside)
	}
}

// 20 §3 "Folder": in the probe's link name _Archo_probe_<packageId>, characters other than
// letters, digits, . and - become _.
func TestRule20ProbeLinkNameCharacters(t *testing.T) {
	t.Parallel()
	e, probe := probeEnv(t)
	e.WriteMod(probe, testkit.Mod{PackageID: "Probe.Sc+en~a-rio", Name: "Probe", Author: "probe"})
	var during []string
	start := fakeTestGame(t, "probe", probeLog)
	e.App.TestGameStart = func(cmd *exec.Cmd) error {
		during = linkNames(t, filepath.Join(e.Game, "Mods"))
		return start(cmd)
	}
	r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Probe: probe, Timeout: 5 * time.Second, Settle: time.Millisecond})
	if r == nil {
		t.Fatal(err)
	}
	want := app.DeployPrefix + "probe_Probe.Sc_en_a-rio"
	if len(during) != 1 || !strings.EqualFold(during[0], want) {
		t.Fatalf("links during the run %v, want %s", during, want)
	}
}

// 20 §3 "Report" and "Comparisons": a cluster from the probe's own code names no Mod (the
// probe has no analysis); against the player's log a probe run reaches what a map run
// reaches: a new game, not a save load.
func TestRule20ProbeClustersAndReach(t *testing.T) {
	t.Parallel()
	e, probe := probeEnv(t)
	writePlayerLog(e, "Initializing new game with mods:\n  - ludeon.rimworld\n\n"+comparisonLog("OnMap")+
		"Loading game from file Colony with mods:\n  - ludeon.rimworld\n\n"+comparisonLog("AfterLoad"))
	own := "Exception in Probe setup: System.NullReferenceException: Object reference not set to an instance of an object\n  at ProbeScenario.Scenario.Setup () [0x0] in <0>:0\n\n"
	e.App.TestGameStart = fakeTestGame(t, "probe", own+probeLog)
	r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Probe: probe, Timeout: 5 * time.Second, Settle: time.Millisecond})
	if r == nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range r.Clusters {
		if strings.Contains(c.Message, "Exception in Probe setup") {
			found = true
			if len(c.Mods) != 0 {
				t.Errorf("the probe's own cluster names %v", c.Mods)
			}
		}
	}
	if !found {
		t.Fatalf("clusters %+v", r.Clusters)
	}
	if p := r.PlayerLog; p == nil || p.Fixed != 1 || p.Unreached != 1 || len(r.Fixed) != 1 || !strings.Contains(r.Fixed[0].Message, "OnMap") {
		t.Fatalf("player log %+v, fixed %+v", r.PlayerLog, r.Fixed)
	}
}

package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestRule19LagRunLimit: the lag analysis's test run is limited by twice the last load time
// plus the few minutes Archo Monitor's stages take, not by the ticks it asks for to keep
// the run from stopping at an autosave (a limit of 925 hours before); a run that never
// loaded the save is reported by its own reason, not as an Archo Monitor too old (19 §10, 20 §2).
func TestRule19LagRunLimit(t *testing.T) {
	t.Parallel()
	runs := t.TempDir()
	prev := filepath.Join(runs, "20261210-080000")
	if err := os.MkdirAll(prev, 0o755); err != nil {
		t.Fatal(err)
	}
	rep := `{"status":"save","args":[],"save":{"name":"Colony"},"load_seconds":90,"ticks":4000}`
	if err := os.WriteFile(filepath.Join(prev, "report.json"), []byte(rep), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := testRunTimeout(runs, "", "save", lagTicks, lagAfterLoad), 3*time.Minute+lagAfterLoad; got != want {
		t.Fatalf("lag run limit %s, want %s", got, want)
	}
	if got := testRunTimeout(runs, "", "save", lagTicks, lagAfterLoad); got > time.Hour {
		t.Fatalf("lag run limit %s", got)
	}
	// an ordinary save run still counts its ticks
	if got, want := testRunTimeout(runs, "", "save", 4000+36000, 0), 3*time.Minute+20*time.Minute; got != want {
		t.Fatalf("save run limit %s, want %s", got, want)
	}
	for _, s := range []string{"offline-failed", "start-failed", "timeout", "crashed"} {
		if !lagRunFailed(s) {
			t.Errorf("%s: not taken for a run that never loaded the save", s)
		}
	}
	for _, s := range []string{"save", "exited", "incomplete"} {
		if lagRunFailed(s) {
			t.Errorf("%s: taken for a failed run", s)
		}
	}
}

// TestRule19LagEstimate: before an analysis starts, its time and memory come from the Game
// Config's earlier test runs: the newest deep analysis's whole time and peak memory, else
// the newest save run's load time plus Monitor's recording; with neither the time is
// unknown, never made up. The recording's length is Monitor's own stages (19 §10).
func TestRule19LagEstimate(t *testing.T) {
	t.Parallel()
	a := &App{Home: t.TempDir()}
	runs := filepath.Join(a.Home, "tests", "env1", "runs")
	write := func(name, rep string) {
		t.Helper()
		dir := filepath.Join(runs, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "report.json"), []byte(rep), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if e := a.EstimateLag("env1"); e.From != "" || e.Total != 0 || e.Load != 0 || e.PeakMB != 0 || e.Limit != lagAfterLoad || e.Record != LagRecordTime(true) {
		t.Fatalf("no runs: %+v", e)
	}
	write("20261210-080000", `{"status":"save","args":["-savedatafolder=x"],"save":{"name":"Colony"},"load_seconds":90,"total_seconds":120,"peak_memory_mb":7000}`)
	e := a.EstimateLag("env1")
	if e.From != "test run" || e.Load != 90*time.Second || e.Total != 90*time.Second+LagRecordTime(true) || e.PeakMB != 7000 || e.Limit != 3*time.Minute+lagAfterLoad {
		t.Fatalf("after a save run: %+v", e)
	}
	write("20261211-080000", `{"status":"exited","args":["-archoperf=deep"],"save":{"name":"Colony"},"load_seconds":80,"total_seconds":241.4,"peak_memory_mb":9100}`)
	write("20261212-080000", `{"status":"menu","args":[],"load_seconds":30}`) // no save: not counted
	e = a.EstimateLag("env1")
	if e.From != "analysis" || e.Total != 241*time.Second || e.PeakMB != 9100 {
		t.Fatalf("after an analysis: %+v", e)
	}
	// Monitor's stages, as monitor/src/Perf.cs has them
	b, err := os.ReadFile(filepath.Join("..", "..", "monitor", "src", "Perf.cs"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := os.ReadFile(filepath.Join("..", "..", "monitor", "src", "PerfMath.cs"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b) + string(m)
	for _, want := range []string{"WarmupS = 2, SampleS = 12, SampleMaxS = 60", "const int MaxBatches = 6;", "ReadyFrames = 300,", "TimeSpeed.Paused, TimeSpeed.Normal, TimeSpeed.Superfast"} {
		if !strings.Contains(src, want) {
			t.Errorf("Perf.cs no longer has %q: LagRecordTime's stages are out of date", want)
		}
	}
	if got, want := LagRecordTime(true), 5*time.Second+9*14*time.Second; got != want {
		t.Errorf("deep recording %s, want %s", got, want)
	}
}

// TestLagChildSteps: the window reads the steps `archo lag` prints and takes its last other
// line for the reason of a failure.
func TestLagChildSteps(t *testing.T) {
	t.Parallel()
	var steps []LagStep
	out := strings.Join([]string{"preparing test data for plan:x", LagStepLine(LagStart), LagStepLine(LagLoad), "progress: lag nonsense", LagStepLine(LagRecord), LagStepLine(LagRead), "error: the lag analysis did not run", ""}, "\n")
	last := readLagOutput(strings.NewReader(out), func(s LagStep) { steps = append(steps, s) })
	if !slices.Equal(steps, LagSteps) {
		t.Fatalf("steps %v", steps)
	}
	if last != "error: the lag analysis did not run" {
		t.Fatalf("last line %q", last)
	}
}

// TestLagNamesMonitorsLastStep: with no perf record, the log's last Archo Monitor progress
// line is what the lag error names (19 §10; the 12-14 Linux VM run stopped with no trace).
func TestLagNamesMonitorsLastStep(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ArchoMonitor.log")
	log := `{"timestamp":"2026-12-09 12:00:00.000","level":"INFO","message":"[Archo Monitor] session s","details":"","count":1,"context":{"session":"s"},"source":"archo-monitor","schema":1,"kind":"session"}` + "\n" +
		`{"timestamp":"2026-12-09 12:01:00.000","level":"INFO","message":"[Archo Monitor] perf wait: long event","details":"","count":1,"context":{"perfStep":{"step":"wait","text":"long event"}},"source":"archo-monitor","schema":1,"kind":"perf-step"}` + "\n"
	if err := os.WriteFile(path, []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	rec, step, err := newestPerf(path)
	if err != nil || rec != nil || step == nil || step.Step != "wait" || step.Text != "long event" {
		t.Fatalf("newestPerf: %v, %+v, %v", rec, step, err)
	}
}

// A failed write to either slot leaves both saved analyses alone.
func TestLagHistoryWriteFailure(t *testing.T) {
	a, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	for _, key := range []string{"lag:env", "lag-prev:env"} {
		if err := a.Store.SetMeta("lag:env", "A"); err != nil {
			t.Fatal(err)
		}
		if err := a.Store.SetMeta("lag-prev:env", "before A"); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Store.DB.Exec("CREATE TRIGGER reject_lag BEFORE UPDATE ON meta WHEN NEW.key='" + key + "' BEGIN SELECT RAISE(ABORT,'disk full'); END"); err != nil {
			t.Fatal(err)
		}
		err := a.keepLag(&LagResult{EnvID: "env", Save: "B"})
		if err == nil || !strings.Contains(err.Error(), "disk full") || a.Store.Meta("lag:env") != "A" || a.Store.Meta("lag-prev:env") != "before A" {
			t.Errorf("%s: %v, latest=%s previous=%s", key, err, a.Store.Meta("lag:env"), a.Store.Meta("lag-prev:env"))
		}
		if _, err := a.Store.DB.Exec("DROP TRIGGER reject_lag"); err != nil {
			t.Fatal(err)
		}
	}
}

// TestRule19LagOldRecordIsNotThisRuns: the test data folder keeps the last analysis's
// ArchoMonitor.log. When Archo Monitor did not write a new one (it was taken out of the list,
// or the game crashed first), its record is not taken for this run's result: an analysis of
// a changed list showed the old figures as done (19 §10, player report 2026-12-30).
func TestRule19LagOldRecordIsNotThisRuns(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "ArchoMonitor.log")
	line := `{"timestamp":"2026-12-09 12:00:00.000","level":"INFO","message":"[Archo Monitor] session s","details":"","count":1,"context":{"session":"s"},"source":"archo-monitor","schema":1,"kind":"session"}` + "\n" +
		`{"timestamp":"2026-12-09 12:30:00.000","level":"INFO","message":"[Archo Monitor] perf analysis deep","details":"","count":1,"context":{"perf":{"v":1,"mode":"analysis","deep":true,"complete":true,"save":"Colony","mods":3,"stages":[{"speed":"Paused","frames":700,"seconds":12,"fps":58.3}]}},"source":"archo-monitor","schema":1,"kind":"perf"}` + "\n"
	none := stampOf(path)
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	if rec, _, err := perfSince(path, none); err != nil || rec == nil {
		t.Fatalf("a new log: %v, %v", rec, err)
	}
	before := stampOf(path)
	if rec, step, err := perfSince(path, before); err != nil || rec != nil || step != nil {
		t.Fatalf("the last run's log: %v, %v, %v", rec, step, err)
	}
	later := before.mod.Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil { // the same length, written again
		t.Fatal(err)
	}
	if rec, _, err := perfSince(path, before); err != nil || rec == nil {
		t.Fatalf("written again: %v, %v", rec, err)
	}
}

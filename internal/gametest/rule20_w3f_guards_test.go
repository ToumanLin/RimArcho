package gametest

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 20 §2: a save run refuses a test map and a probe (--map and --probe with --save) before
// anything is prepared or started.
func TestRule20SaveRefusesMapOrProbe(t *testing.T) {
	for _, mode := range []string{"map", "probe"} {
		o := testOptions(t, "idle", false)
		o.Save = filepath.Join(t.TempDir(), "colony.rws")
		writeTestFile(t, o.Save, "<savegame></savegame>")
		o.Map, o.Probe = mode == "map", mode == "probe"
		started := false
		o.Start = func(*exec.Cmd) error { started = true; return errors.New("no game in a test") }
		if r, err := Run(context.Background(), o); err == nil || r != nil || started {
			t.Errorf("save with %s: result %+v, error %v, started %v", mode, r, err, started)
		}
	}
}

// 20 §2: autosaveIntervalDays is written only in a run with ticks; a run without them
// leaves it out of the run's Prefs.xml.
func TestRule20AutosaveIntervalOnlyWithTicks(t *testing.T) {
	for _, save := range []bool{false, true} {
		base := t.TempDir()
		o := Options{DataDir: filepath.Join(base, "data"), RunDir: filepath.Join(base, "run"), Map: !save}
		if save {
			o.Save = filepath.Join(base, "Colony.rws")
			writeTestFile(t, o.Save, "<savegame/>")
		}
		if err := prepareData(o); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(o.DataDir, "Config", "Prefs.xml"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "autosaveIntervalDays") {
			t.Errorf("save %v without ticks: Prefs.xml sets the autosave interval:\n%s", save, b)
		}
	}
}

// 20 §2: the runner reports the longest quiet log from 60 s (StallMin) on.
func TestRule20StallReportedFromSixtySeconds(t *testing.T) {
	launch := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	for quiet, reported := range map[int]bool{59: false, 60: true} {
		end := launch.Add(time.Duration(quiet) * time.Second)
		g := &gameRun{o: Options{RunDir: t.TempDir(), Now: func() time.Time { return end }}, launch: launch, result: &Result{Status: "timeout"}}
		if err := g.saveResult(); err != nil {
			t.Fatal(err)
		}
		if (g.result.StallSeconds > 0) != reported {
			t.Errorf("%d s quiet: stall_seconds %v, want reported %v", quiet, g.result.StallSeconds, reported)
		}
	}
}

// 20 §2: map_seconds runs from the new-game line (a save run's load line) to the stop.
func TestRule20MapSecondsFromMarker(t *testing.T) {
	launch := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	at := func(s int) time.Time { return launch.Add(time.Duration(s) * time.Second) }
	for _, save := range []bool{false, true} {
		g := &gameRun{o: Options{RunDir: t.TempDir(), Now: func() time.Time { return at(100) }}, launch: launch, result: &Result{Status: "map"}}
		g.tail.newAt = at(40)
		if save {
			g.o.Save = "Colony.rws"
			g.tail.saveAt = at(70)
		}
		if err := g.saveResult(); err != nil {
			t.Fatal(err)
		}
		if want := map[bool]float64{false: 60, true: 30}[save]; g.result.MapSeconds != want {
			t.Errorf("save %v: map_seconds %v, want %v", save, g.result.MapSeconds, want)
		}
	}
}

// 20 §2: load_seconds runs from launch to arrival, also in a run that stops at the first
// autosave after its ticks.
func TestRule20TicksRunLoadSeconds(t *testing.T) {
	o := testOptions(t, "ticks", false)
	o.Map, o.Ticks, o.MapQuiet = true, 3000, time.Hour
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if r.TicksReached != 3000 || r.LoadSeconds <= 0 || r.LoadSeconds > r.TotalSeconds {
		t.Fatalf("result %+v", r)
	}
}

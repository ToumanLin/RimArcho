package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	_ "github.com/ToumanLin/RimArcho/internal/view" // perf export's documents
)

// TestRule19PerfCommands: 19 §10.1: everything the window does with a performance report
// works from the command line: run two sides in turn, list, show, put two side by side,
// export and open, name, pin, delete and restore; an export never overwrites a file.
func TestRule19PerfCommands(t *testing.T) {
	t.Parallel()
	e := perfEnv(t, func(o app.LagOptions) (*app.LagResult, error) {
		if o.Plan == "plan:Light" {
			return perfResult(200, 0), nil
		}
		return perfResult(100, 0.3, "boom"), nil
	})
	has := func(out string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("missing %q in\n%s", w, out)
			}
		}
	}
	has(e.MustRun("perf", "list"), "performance reports: 0")
	out := e.MustRun("perf", "run", "Colony", "--plan", "Main", "--plan-b", "Light", "--times", "3", "--deep", "--name", "lists")
	has(out, "lists", "speed 3: B 100% faster (the runs do not overlap)", "tester.slow", "order: A B B A A B", "errors only one side has (1)", "only in A: tester.slow")
	has(e.MustRun("perf", "run", "Colony", "--plan", "Main", "--plan-b", "Light", "--name", "once"), "cannot tell a change from noise")
	has(e.MustRun("perf", "run", "Colony", "--plan", "Light", "--name", "single"), "Superfast")
	has(e.MustRun("perf", "list"), "performance reports: 3", "B 100% faster", "lists", "once", "single")
	has(e.MustRun("perf", "compare", "lists:a", "lists:b"), "the two ran at different times", "B 100% faster")

	var r app.PerfReport
	if err := json.Unmarshal([]byte(e.MustRun("perf", "show", "lists", "--json")), &r); err != nil || len(r.Runs) != 6 {
		t.Fatalf("show --json: %v, %d runs", err, len(r.Runs))
	}
	file := filepath.Join(t.TempDir(), "r"+app.PerfFileExt)
	e.MustRun("perf", "export", "lists", "--format", "data", "--out", file)
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if out, code := e.Run("perf", "export", "lists", "--format", "html", "--out", file); code == 0 || !strings.Contains(out, "exists") {
		t.Errorf("an export over a file: %d %s", code, out)
	}
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Error("the file was overwritten")
	}
	has(e.MustRun("perf", "export", "lists", "--format", "html"), "<!DOCTYPE html>", "Slow Mod")
	has(e.MustRun("perf", "export", "lists"), "Slow Mod")
	has(e.MustRun("perf", "open", file), "B 100% faster")
	has(e.MustRun("perf", "list"), "performance reports: 4", "from a file")

	e.MustRun("perf", "rename", "single", "plain")
	has(e.MustRun("perf", "pin", "plain"), "pinned: plain")
	has(e.MustRun("perf", "pin", "plain", "--off"), "unpinned: plain")
	gone := e.MustRun("perf", "delete", "plain")
	has(gone, "archo perf restore ")
	if _, code := e.Run("perf", "show", "plain"); code == 0 {
		t.Error("a deleted report is still shown")
	}
	id := strings.Fields(strings.SplitN(gone, "deleted ", 2)[1])[0]
	e.MustRun("perf", "restore", id)
	e.MustRun("perf", "show", "plain")
	for _, bad := range [][]string{{"perf", "run", "Colony", "Colony", "--compare"}, {"perf", "run", "Colony", "--times", "x"}, {"perf", "export", "lists", "--format", "pdf"}, {"perf", "run", "Colony", "--timeout", "-1s"}} {
		if out, code := e.Run(bad...); code == 0 {
			t.Errorf("%v passed: %s", bad, out)
		}
	}
}

// TestRule19PerfEstimate: 19 §10.1: a comparison's time is its runs' times together, from the
// Game Config's own earlier runs; a run of the other kind (with or without method timing)
// lends its load only.
func TestRule19PerfEstimate(t *testing.T) {
	t.Parallel()
	e := perfEnv(t, nil)
	spec := app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Save: "Colony"}, B: app.PerfSideSpec{Plan: "Light"}, Times: 3, Deep: true}
	if total, runs, err := e.App.EstimatePerf(spec); err != nil || total != 0 || runs != 6 {
		t.Fatalf("with nothing to go by: %v, %d runs, %v", total, runs, err)
	}
	cur, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(e.App.Home, "tests", cur.ID, "runs", "20270101-100000", "report.json"),
		`{"status":"exited","args":["-archoperf"],"save":{},"load_seconds":60,"total_seconds":130}`)
	if total, _, _ := e.App.EstimatePerf(spec); total != 6*(time.Minute+app.LagRecordTime(true)) {
		t.Errorf("from an analysis without method timing: %v", total)
	}
	spec.Deep = false
	if total, _, _ := e.App.EstimatePerf(spec); total != 6*130*time.Second {
		t.Errorf("from an analysis of the same kind: %v", total)
	}
	if out := e.MustRun("perf", "run", "Colony", "--plan-b", "Light", "--times", "3", "--estimate"); !strings.Contains(out, "6 runs") || !strings.Contains(out, "about 13m") {
		t.Errorf("--estimate:\n%s", out)
	}
}

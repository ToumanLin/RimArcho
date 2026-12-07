package app_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 20 §2: a test run's baseline is an earlier run of the same save: a plain run never
// compares with a save run's report of the same plan.
func TestRule20BaselineNeedsSameSave(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	runs := filepath.Join(e.Home, "tests", st.Ix.Env.ID, "runs")
	old := filepath.Join(runs, e.Now().Add(-time.Second).Format("20060102-150405"))
	b, err := json.Marshal(map[string]any{"plan": app.PlanRef(st.Plan), "status": "timeout", "save": map[string]any{"name": "Colony", "path": "Colony.rws"}})
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(old, "report.json"), string(b))
	e.WriteFile(filepath.Join(old, "Player.log"), comparisonLog("Retained"))
	if r := runComparisonJSON(t, e, comparisonLog("Retained")); r.Baseline != nil {
		t.Fatalf("a plain run took a save run as its baseline: %+v", r.Baseline)
	}
}

// 20 §2: a save run's report flags save.order_differs when the plan has the save's Mods in
// another order, and not when the order is the same.
func TestRule20SaveOrderDiffers(t *testing.T) {
	t.Parallel()
	e := playEnv(t)
	e.WriteSave("Same.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "test.played"}})
	e.WriteSave("Swapped.rws", testkit.SaveSpec{Mods: []string{"test.played", "ludeon.rimworld"}})
	for save, want := range map[string]bool{"Same": false, "Swapped": true} {
		e.App.TestGameStart = fakeTestGame(t, "autosave", "Loading game from file autostart with mods:\n  - ludeon.rimworld\n  - test.played\n\n")
		r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Save: save, Timeout: 20 * time.Second})
		if err != nil || r.Save == nil {
			t.Fatalf("%s: %+v, %v", save, r, err)
		}
		if r.Save.OrderDiffers != want {
			t.Errorf("%s: order_differs %v, want %v", save, r.Save.OrderDiffers, want)
		}
	}
}

// 20 §2: neither comparison changes the exit code: a run that reached its target without
// error clusters succeeds whatever is gone from the baseline or fixed since the player's log.
func TestRule20ComparisonsKeepExitCode(t *testing.T) {
	t.Parallel()
	r := &app.TestRunReport{Status: "menu", Counts: map[string]int{},
		Baseline:  &app.TestRunBaseline{Present: 1, Gone: 2, Unreached: 1},
		PlayerLog: &app.TestRunPlayerLog{Present: 1, Fixed: 3, Unreached: 1}}
	if !r.Success() {
		t.Fatalf("a clean run with comparisons failed: %+v", r)
	}
}

// 20 §3: a probe run succeeds only with outcome result and no error clusters; an exception
// or no last line fails it.
func TestRule20ProbeSuccessNeedsResult(t *testing.T) {
	t.Parallel()
	for outcome, want := range map[string]bool{"result": true, "exception": false, "none": false} {
		r := &app.TestRunReport{Status: "probe", Counts: map[string]int{}, Probe: &app.TestRunProbe{Outcome: outcome}}
		if got := r.Success(); got != want {
			t.Errorf("outcome %s: success %v, want %v", outcome, got, want)
		}
	}
}

// 20 §2: three clusters with equal class, note, delta, before and confidence fold into one
// entry at the first's place; two do not fold.
func TestRule20ThreeEqualClustersFold(t *testing.T) {
	t.Parallel()
	c := func(msg string) app.TestRunCluster {
		return app.TestRunCluster{Class: "exception", Message: msg, Count: 1, Note: "common kind", Delta: "new", Before: "absent", Confidence: "likely"}
	}
	other := app.TestRunCluster{Class: "xml-load", Message: "other", Count: 1, Mods: []string{"a.b"}}
	if got := app.FoldClusters([]app.TestRunCluster{c("one"), other, c("two")}); len(got) != 3 {
		t.Fatalf("two equal clusters folded: %+v", got)
	}
	got := app.FoldClusters([]app.TestRunCluster{c("one"), other, c("two"), c("three")})
	if len(got) != 2 || got[0].Class != "exception" || got[0].Count != 3 || got[1].Message != "other" {
		t.Fatalf("three equal clusters: %+v", got)
	}
}

// 20 §2: without Player.log the player's log is Player-prev.log, and the run compares with it.
func TestRule20PlayerLogFallsBackToPrev(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	cur := writePlayerLog(e, comparisonLog("Noise"))
	prev := filepath.Join(filepath.Dir(cur), "Player-prev.log")
	if err := os.Rename(cur, prev); err != nil {
		t.Fatal(err)
	}
	r := testRunWith(t, e, "menu", comparisonLog("Noise"))
	if p := r.PlayerLog; p == nil || p.Path != prev || p.Present != 1 {
		t.Fatalf("player log: %+v", r.PlayerLog)
	}
}

// 20 §2: when the game has no Mods/ folder to link into (here a file stands in its place),
// every Mod the run would link is listed missing with a reason, and the game launches anyway.
func TestRule20NoModsFolderMissingWithReason(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	e.WriteMod(filepath.Join(e.SteamCMD, "1002"), testkit.Sample("test.cmd", "CmdOnly"))
	e.MustRun("scan")
	e.MustRun("enable", "pkg:test.cmd")
	mods := filepath.Join(e.Game, "Mods")
	if err := os.RemoveAll(mods); err != nil {
		t.Fatal(err)
	}
	e.WriteFile(mods, "not a folder")
	e.MustRun("scan")
	start, started := e.App.TestGameStart, false
	e.App.TestGameStart = func(cmd *exec.Cmd) error { started = true; return start(cmd) }
	r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 5 * time.Second, Settle: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if !started || len(r.Linked) != 0 || len(r.Missing) != 1 || r.Missing[0].PackageID != "test.cmd" || r.Missing[0].Reason == "" {
		t.Fatalf("started %v, linked %v, missing %+v", started, r.Linked, r.Missing)
	}
}

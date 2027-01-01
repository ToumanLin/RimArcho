package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// perfEnv is a 1.7 Game Config with the plans Main (two Mods) and Light (one), and a save
// both can load. Its analyses give run's speed 3 and Mod time instead of starting a game.
func perfEnv(t *testing.T, run func(o app.LagOptions) (*app.LagResult, error)) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893\n")
	for _, m := range [][2]string{{"tester.slow", "Slow Mod"}, {"tester.calm", "Calm Mod"}, {app.MonitorPackage, "Archo Monitor"}} {
		e.WriteMod(filepath.Join(e.Game, "Mods", m[1]), testkit.Mod{PackageID: m[0], Name: m[1], Author: "Tester"})
	}
	e.WriteModsConfig("1.7.5028 rev893", "ludeon.rimworld", "tester.calm", app.MonitorPackage)
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("plan", "new", "Light", "--from", "current")
	e.MustRun("plan", "new", "Main", "--from", "current")
	e.MustRun("plan", "use", "Main")
	e.MustRun("enable", "pkg:tester.slow")
	e.WriteSave("Colony.rws", testkit.SaveSpec{Game: "1.7.5028 rev893", Mods: []string{"ludeon.rimworld", "tester.calm"}})
	e.App.LagRunner = func(_ context.Context, o app.LagOptions) (*app.LagResult, error) { return run(o) }
	return e
}

func perfResult(tps, slowShare float64, keys ...string) *app.LagResult {
	r := &app.LagResult{At: time.Now(), Deep: true, RunStatus: "exited", LoadSeconds: 40, PeakMemoryMB: 3000,
		Perf: &logs.PerfRecord{V: 4, Deep: true, Complete: true, Mods: 3,
			Stages: []logs.PerfStage{{Speed: "Normal", TPS: 60, FPS: 60, Target: 60}, {Speed: "Superfast", TPS: tps, FPS: 30, Target: 360}},
			Cost:   &logs.PerfCost{TotalMs: 1000, MeasuredMs: 900, ModsMs: 500, ModCount: 2, Mods: []logs.PerfModCost{{ID: "tester.calm", Ms: 20, Share: 0.02}}}}}
	if slowShare > 0 {
		r.Perf.Cost.Mods = append(r.Perf.Cost.Mods, logs.PerfModCost{ID: "Tester.Slow", Ms: slowShare * 1000, Share: slowShare})
	}
	for _, k := range keys {
		r.ErrorKeys = append(r.ErrorKeys, k)
		r.Errors = append(r.Errors, app.PerfError{Key: k, Class: "exception", Message: "error " + k, Count: 2, Mods: []string{"Slow Mod"}})
	}
	return r
}

func perfKinds(l []app.PerfSummary) (out []string) {
	for _, s := range l {
		out = append(out, s.Kind+":"+s.Title)
	}
	return out
}

// TestRule19PerfKept: 19 §10.1: every analysis is a report of its own that holds the save,
// the list with Mod names, the game version, the errors, the load time and the memory; it
// outlives the next analyses and its run folder, can be named, pinned (first in the list),
// deleted and brought back, and the newest single one is the Game Config's analysis.
func TestRule19PerfKept(t *testing.T) {
	t.Parallel()
	tps := 100.0
	e := perfEnv(t, func(app.LagOptions) (*app.LagResult, error) { tps += 10; return perfResult(tps, 0.3, "k1"), nil })
	a := e.App
	for range 4 {
		if _, err := a.AnalyzeLag(context.Background(), app.LagOptions{Save: "Colony", Deep: true}); err != nil {
			t.Fatal(err)
		}
		e.Advance(time.Hour)
	}
	l := a.PerfReports()
	if len(l) != 4 || l[0].Sides[0].TPS != 140 || l[3].Sides[0].TPS != 110 || l[0].Title != "Colony" {
		t.Fatalf("reports %+v", l)
	}
	r, err := a.PerfReport("last")
	if err != nil {
		t.Fatal(err)
	}
	s := r.Sides[0]
	if s.Save != "Colony" || s.Plan != "Main" || s.GameVersion != "1.7.5028 rev893" || s.SavedAt.IsZero() || len(s.Mods) != 4 || s.Mods[3].Name != "Slow Mod" {
		t.Fatalf("side %+v", s)
	}
	if run := r.Runs[0]; run.LoadSeconds != 40 || run.PeakMemoryMB != 3000 || len(run.Errors) != 1 || run.Errors[0].Message != "error k1" {
		t.Fatalf("run %+v", run)
	}
	old := l[3].ID
	if _, err := a.RenamePerf(old, "  Before the update "); err != nil {
		t.Fatal(err)
	}
	if _, err := a.PinPerf("before the update", true); err != nil { // by name, any case
		t.Fatal(err)
	}
	if l = a.PerfReports(); l[0].ID != old || l[0].Title != "Before the update" || !l[0].Pinned {
		t.Fatalf("pinned first: %+v", l)
	}
	envID := s.EnvID
	newest, _ := a.PerfReport("last")
	if last, prev := a.LastLag(envID), a.LagBefore(envID, a.LastLag(envID).Report); last == nil || prev == nil || last.Perf.Stages[1].TPS != 140 || prev.Perf.Stages[1].TPS != 130 {
		t.Fatalf("newest %+v, before %+v", last, prev)
	}
	if _, err := a.DeletePerf(newest.ID); err != nil {
		t.Fatal(err)
	}
	if last := a.LastLag(envID); last == nil || last.Perf.Stages[1].TPS != 130 || len(a.PerfReports()) != 3 {
		t.Fatalf("after the delete: %+v", last)
	}
	if err := a.RestorePerf(newest.ID); err != nil || len(a.PerfReports()) != 4 {
		t.Fatalf("undo: %v, %d reports", err, len(a.PerfReports()))
	}
	// a week later the deleted file is gone for good
	if _, err := a.DeletePerf(newest.ID); err != nil {
		t.Fatal(err)
	}
	e.Advance(8 * 24 * time.Hour)
	a.PerfReports()
	if err := a.RestorePerf(newest.ID); !errors.Is(err, app.ErrNoPerfReport) {
		t.Fatalf("restored after a week: %v", err)
	}
	for _, bad := range []string{"../lag", `..\x-report`, "", "20270101/0000"} {
		if err := a.RestorePerf(bad); !errors.Is(err, app.ErrNoPerfReport) {
			t.Errorf("restore %q: %v", bad, err)
		}
	}
}

// TestRule19PerfCarriedOver: the two analyses older versions kept in the database become
// reports once; one deleted afterwards does not come back.
func TestRule19PerfCarriedOver(t *testing.T) {
	t.Parallel()
	e := perfEnv(t, nil)
	a := e.App
	env, err := a.Env()
	if err != nil {
		t.Fatal(err)
	}
	for key, at := range map[string]time.Time{"lag:": e.Now(), "lag-prev:": e.Now().Add(-time.Hour)} {
		r := perfResult(200, 0.1)
		r.EnvID, r.Env, r.Save, r.Plan, r.At = env.ID, env.Name, "Old colony", "Main", at
		b, _ := json.Marshal(r)
		if err := a.Store.SetMeta(key+env.ID, string(b)); err != nil {
			t.Fatal(err)
		}
	}
	if l := a.PerfReports(); len(l) != 2 || l[0].Title != "Old colony" || a.LastLag(env.ID) == nil || a.LagBefore(env.ID, l[0].ID) == nil {
		t.Fatalf("carried over %+v", l)
	}
	if left, _ := a.Store.MetaWithPrefix("lag:", "lag-prev:"); len(left) != 0 {
		t.Fatalf("keys left %v", left)
	}
	if _, err := a.DeletePerf("last"); err != nil || len(a.PerfReports()) != 1 {
		t.Fatalf("deleted: %v, %+v", err, a.PerfReports())
	}
}

// TestRule19PerfCompareRuns: a comparison runs its sides in turn (A B B A A B), the save of A
// on both when B names none; a failed run is in the report with its reason and costs no
// other; each event says the run, its side and what it measured.
func TestRule19PerfCompareRuns(t *testing.T) {
	t.Parallel()
	var order []string
	n := 0
	e := perfEnv(t, func(o app.LagOptions) (*app.LagResult, error) {
		n++
		order = append(order, strings.TrimPrefix(o.Plan, "plan:"))
		if !strings.HasSuffix(o.Save, "Colony.rws") || !o.Deep {
			t.Errorf("run %d: %+v", n, o)
		}
		if n == 4 {
			return nil, errors.New("the game crashed\nmore")
		}
		if o.Plan == "plan:Main" {
			return perfResult(100+float64(n), 0.3, "both", "slow"), nil
		}
		return perfResult(200+float64(n), 0, "both"), nil
	})
	var events []app.PerfEvent
	spec := app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Plan: "Main", Save: "Colony"}, B: app.PerfSideSpec{Plan: "Light"}, Times: 3, Deep: true, Name: "Without Slow"}
	r, err := e.App.RunPerf(context.Background(), spec, app.PerfHooks{Event: func(ev app.PerfEvent) { events = append(events, ev) }})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Main", "Light", "Light", "Main", "Main", "Light"}; !slices.Equal(order, want) {
		t.Fatalf("order %v, want %v", order, want)
	}
	if len(r.Runs) != 6 || r.OK() != 5 || r.Asked() != 6 || r.Runs[3].Error != "the game crashed" || r.Runs[3].Perf != nil {
		t.Fatalf("runs %+v", r.Runs)
	}
	if len(events) != 12 || events[1].State != "done" || events[1].TPS != 101 || events[1].Errors != 2 || events[7].State != "failed" || events[7].Side != 0 || events[11].ID != r.ID {
		t.Fatalf("events %+v", events)
	}
	kept, err := e.App.PerfReport("Without Slow")
	if err != nil {
		t.Fatal(err)
	}
	c := app.ComparePerf(kept)
	if s := c.Speed(app.PerfSpeed3); s.Verdict != "up" || s.Change < 0.9 {
		t.Fatalf("speed 3 %+v", s)
	}
	if s := c.Speed(app.PerfSpeed1); s.Verdict != "same" {
		t.Fatalf("speed 1 %+v", s)
	}
	if m := c.Mods[0]; m.ID != "tester.slow" || m.Name != "Slow Mod" || m.Verdict != "down" || !m.InA || m.InB || m.B != 0 {
		t.Fatalf("Mods %+v", c.Mods)
	}
	if len(c.Errors) != 1 || c.Errors[0].Side != 0 || c.Errors[0].Key != "slow" || c.Errors[0].Runs != 2 || c.Errors[0].Of != 2 || c.NewErrors(1) != 0 {
		t.Fatalf("errors %+v", c.Errors)
	}
	if d := c.Diff; d.Save || d.Config || d.Game || len(d.OnlyA) != 1 || d.OnlyA[0].ID != "tester.slow" || len(d.OnlyB)+len(d.Versions) != 0 {
		t.Fatalf("difference %+v", d)
	}
	// a comparison is not the Game Config's newest analysis
	if e.App.LastLag(kept.Sides[0].EnvID) != nil {
		t.Fatal("a comparison became the newest analysis")
	}
}

// TestRule19PerfStop: a stop keeps the runs that had finished and drops the one under way;
// stopped before any finished, and when every run fails, no report is kept.
func TestRule19PerfStop(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	n, stopAt := 0, 4
	e := perfEnv(t, func(app.LagOptions) (*app.LagResult, error) {
		if n++; n == stopAt {
			cancel()
			return nil, context.Canceled
		}
		return perfResult(100, 0.1), nil
	})
	spec := app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Save: "Colony"}, B: app.PerfSideSpec{Plan: "Light"}, Times: 3}
	r, err := e.App.RunPerf(ctx, spec, app.PerfHooks{})
	if err != nil || len(r.Runs) != 3 || r.Asked() != 6 {
		t.Fatalf("stopped in run 4: %+v, %v", r, err)
	}
	if l := e.App.PerfReports(); len(l) != 1 || l[0].Done != 3 || l[0].Asked != 6 {
		t.Fatalf("kept %+v", l)
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	n, stopAt = 0, 1
	if _, err := e.App.RunPerf(ctx, spec, app.PerfHooks{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("stopped in run 1: %v", err)
	}
	e.App.LagRunner = func(context.Context, app.LagOptions) (*app.LagResult, error) { return nil, errors.New("no display") }
	if _, err := e.App.RunPerf(context.Background(), spec, app.PerfHooks{}); err == nil || err.Error() != "no display" {
		t.Fatalf("every run failed: %v", err)
	}
	if l := e.App.PerfReports(); len(l) != 1 {
		t.Fatalf("an empty report was kept: %v", perfKinds(l))
	}
}

// TestRule19PerfListChanged: a list edited while its runs go on is not that side any more:
// the later runs are refused with the reason instead of being mixed in.
func TestRule19PerfListChanged(t *testing.T) {
	t.Parallel()
	n := 0
	var e *testkit.Env
	e = perfEnv(t, func(app.LagOptions) (*app.LagResult, error) {
		if n++; n == 2 {
			e.MustRun("disable", "pkg:tester.slow")
		}
		return perfResult(100, 0.1), nil
	})
	spec := app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Save: "Colony"}, B: app.PerfSideSpec{Plan: "Light"}, Times: 3}
	r, err := e.App.RunPerf(context.Background(), spec, app.PerfHooks{})
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range r.Runs[2:] {
		if (run.Side == 0) != (run.Error != "") || run.Side == 0 && !strings.Contains(run.Error, "changed after the first run") {
			t.Fatalf("run %+v", run)
		}
	}
}

// TestRule19PerfRefusals: what cannot run is refused before the game starts once, and a
// comparison's refusal names its side.
func TestRule19PerfRefusals(t *testing.T) {
	t.Parallel()
	e := perfEnv(t, func(app.LagOptions) (*app.LagResult, error) { t.Error("a run started"); return nil, errors.New("x") })
	for want, spec := range map[string]app.PerfSpec{
		"needs a save":   {Kind: app.PerfSingle},
		"side B: ":       {Kind: app.PerfCompare, A: app.PerfSideSpec{Save: "Colony"}, B: app.PerfSideSpec{Plan: "Nope"}},
		"2 to 20 saves":  {Kind: app.PerfGrowth, Saves: []string{"Colony"}},
		"1 to 20 times":  {Kind: app.PerfSingle, A: app.PerfSideSpec{Save: "Colony"}, Times: 99},
		"unknown kind":   {Kind: "x", A: app.PerfSideSpec{Save: "Colony"}},
		"Gone: test run": {Kind: app.PerfGrowth, Saves: []string{"Colony", "Gone"}},
	} {
		if _, err := e.App.RunPerf(context.Background(), spec, app.PerfHooks{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v, want %q", spec, err, want)
		}
	}
}

// TestRule19PerfGrowth: a colony's saves run with one list, oldest first whatever order they
// were given in.
func TestRule19PerfGrowth(t *testing.T) {
	t.Parallel()
	speed := map[string]float64{"Year1.rws": 300, "Year2.rws": 250, "Year3.rws": 200, "Year4.rws": 120}
	e := perfEnv(t, func(o app.LagOptions) (*app.LagResult, error) {
		return perfResult(speed[filepath.Base(o.Save)], 0.1), nil
	})
	for i, f := range []string{"Year1.rws", "Year2.rws", "Year3.rws", "Year4.rws"} {
		p := e.WriteSave(f, testkit.SaveSpec{Game: "1.7.5028 rev893", Mods: []string{"ludeon.rimworld", "tester.calm"}})
		at := e.Now().Add(time.Duration(i-10) * 24 * time.Hour)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	r, err := e.App.RunPerf(context.Background(), app.PerfSpec{Kind: app.PerfGrowth, Saves: []string{"Year3", "Year1", "Year4", "Year2"}}, app.PerfHooks{})
	if err != nil {
		t.Fatal(err)
	}
	s := e.App.PerfReports()[0]
	if r.DefaultName() != "Year1 – Year4" || s.Trend.Verdict != "down" || s.Trend.From != 300 || s.Trend.To != 120 || s.Sides[1].TPS != 250 {
		t.Fatalf("growth %+v", s)
	}
}

// TestRule19PerfSideBySide: two kept reports read side by side as a comparison that says its
// runs did not take turns and, with one run a side, cannot tell a change; it is not kept.
func TestRule19PerfSideBySide(t *testing.T) {
	t.Parallel()
	tps := 100.0
	e := perfEnv(t, func(app.LagOptions) (*app.LagResult, error) { tps *= 2; return perfResult(tps, 0.1), nil })
	for range 2 {
		if _, err := e.App.AnalyzeLag(context.Background(), app.LagOptions{Save: "Colony"}); err != nil {
			t.Fatal(err)
		}
		e.Advance(time.Minute)
	}
	l := e.App.PerfReports()
	r, err := e.App.PerfReport(l[1].ID + "+" + l[0].ID)
	if err != nil || !r.Apart || r.Kind != app.PerfCompare || r.ID != "" {
		t.Fatalf("side by side %+v, %v", r, err)
	}
	if c := app.ComparePerf(r).Speed(app.PerfSpeed3); c.Verdict != "unsure" || c.Change != 1 {
		t.Fatalf("one run a side: %+v", c)
	}
	cmp, err := e.App.RunPerf(context.Background(), app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Save: "Colony"}, B: app.PerfSideSpec{Plan: "Light"}}, app.PerfHooks{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.PerfReport(cmp.ID + "+" + l[0].ID); err == nil || !strings.Contains(err.Error(), cmp.ID+":a") {
		t.Fatalf("a comparison as one side: %v", err)
	}
	if r, err = e.App.PerfReport(cmp.ID + ":b+" + l[0].ID); err != nil || r.Sides[0].Plan != "Light" || len(r.Runs) != 2 {
		t.Fatalf("its side B: %+v, %v", r, err)
	}
	if n := len(e.App.PerfReports()); n != 3 {
		t.Fatalf("%d reports kept", n)
	}
}

// TestRule19PerfSetups: settings saved under a name come back as they were; the same name
// replaces them, and deleting one leaves the others.
func TestRule19PerfSetups(t *testing.T) {
	t.Parallel()
	a := testkit.New(t).App
	spec := app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Plan: "Main", Save: "Colony"}, B: app.PerfSideSpec{Plan: "Light"}, Times: 3, Deep: true}
	for _, n := range []string{"weekly", "Before"} {
		if err := a.SavePerfSetup(n, spec); err != nil {
			t.Fatal(err)
		}
	}
	spec.Times = 5
	if err := a.SavePerfSetup("WEEKLY", spec); err != nil {
		t.Fatal(err)
	}
	if l := a.PerfSetups(); len(l) != 2 || l[0].Name != "Before" || l[1].Name != "WEEKLY" || l[1].Spec.Times != 5 || l[1].Spec.B.Plan != "Light" {
		t.Fatalf("setups %+v", l)
	}
	if err := a.DeletePerfSetup("before"); err != nil || len(a.PerfSetups()) != 1 {
		t.Fatalf("delete: %v %+v", err, a.PerfSetups())
	}
	if err := a.SavePerfSetup(" ", spec); err == nil {
		t.Fatal("a setup without a name")
	}
}

// TestRule19PerfNeedsMonitor: 19 §10: a report is refused before its first run when any side's
// list has no Archo Monitor: the one run, side A or side B of a comparison, and several saves.
func TestRule19PerfNeedsMonitor(t *testing.T) {
	t.Parallel()
	runs := 0
	e := perfEnv(t, func(app.LagOptions) (*app.LagResult, error) { runs++; return perfResult(100, 0), nil })
	e.WriteSave("Colony2.rws", testkit.SaveSpec{Game: "1.7.5028 rev893", Mods: []string{"ludeon.rimworld", "tester.calm"}})
	e.MustRun("plan", "new", "Bare", "--from", "current")
	e.MustRun("plan", "use", "Bare")
	e.MustRun("disable", "pkg:"+app.MonitorPackage)
	with, bare := app.PerfSideSpec{Plan: "Main", Save: "Colony"}, app.PerfSideSpec{Plan: "Bare", Save: "Colony"}
	for _, c := range []struct {
		spec app.PerfSpec
		want string
	}{
		{app.PerfSpec{Kind: app.PerfSingle, A: bare}, "the lag analysis needs Archo Monitor"},
		{app.PerfSpec{Kind: app.PerfCompare, A: bare, B: with}, "side A: the lag analysis needs Archo Monitor"},
		{app.PerfSpec{Kind: app.PerfCompare, A: with, B: bare}, "side B: the lag analysis needs Archo Monitor"},
		{app.PerfSpec{Kind: app.PerfGrowth, A: app.PerfSideSpec{Plan: "Bare"}, Saves: []string{"Colony", "Colony2"}}, "the lag analysis needs Archo Monitor"},
	} {
		if _, err := e.App.RunPerf(context.Background(), c.spec, app.PerfHooks{}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v, want %q", c.spec, err, c.want)
		}
	}
	if _, err := e.App.RunPerf(context.Background(), app.PerfSpec{Kind: app.PerfSingle, A: with}, app.PerfHooks{}); err != nil || runs != 1 {
		t.Errorf("with Archo Monitor: %d runs, %v; the refused ones must start none", runs, err)
	}
}

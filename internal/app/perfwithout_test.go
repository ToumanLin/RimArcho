package app_test

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// withoutEnv adds to perfEnv's list a Mod in three parts (studio.ui.main, .work and .bills,
// where .work needs .main), an add-on that needs .work, and another Mod of the same author.
func withoutEnv(t *testing.T, run func(o app.LagOptions) (*app.LagResult, error)) *testkit.Env {
	t.Helper()
	e := perfEnv(t, run)
	mods := []testkit.Mod{
		{PackageID: "Studio.UI.Main", Name: "UI Main", Author: "Studio"},
		{PackageID: "Studio.UI.Work", Name: "UI Work", Author: "Studio", Deps: []string{"Studio.UI.Main"}},
		{PackageID: "Studio.UI.Bills", Name: "UI Bills", Author: "Studio"},
		{PackageID: "fan.workaddon", Name: "Work add-on", Author: "Fan", Deps: []string{"studio.ui.work"}},
		{PackageID: "studio.other", Name: "Other", Author: "Studio"},
	}
	for _, m := range mods {
		e.WriteMod(filepath.Join(e.Game, "Mods", m.Name), m)
	}
	e.MustRun("scan")
	for _, m := range mods {
		e.MustRun("enable", "pkg:"+strings.ToLower(m.PackageID))
	}
	return e
}

func outNames(l []app.PerfWithoutMod) (out []string) {
	for _, m := range l {
		n := m.Name
		if m.Out {
			n = "-" + n
		}
		out = append(out, n)
	}
	return out
}

// TestRule19PerfWithoutList: 19 §10.1: leaving a Mod out takes the Mods that need it out too,
// step by step, unless one is kept; the other parts of the same Mod (same author, same
// package ID up to its last part) are offered and stay; a Mod the list lacks is named.
func TestRule19PerfWithoutList(t *testing.T) {
	t.Parallel()
	e := withoutEnv(t, nil)
	for _, c := range []struct {
		name                      string
		without, keep             []string
		asked, needs, family, out []string
	}{
		{"a part others need", []string{"studio.ui.main"}, nil, []string{"-UI Main"}, []string{"-UI Work", "-Work add-on"}, []string{"UI Bills"}, []string{"studio.ui.main", "studio.ui.work", "fan.workaddon"}},
		{"one kept, and what needs only that one", []string{"studio.ui.main"}, []string{"studio.ui.work"}, []string{"-UI Main"}, []string{"UI Work", "Work add-on"}, []string{"UI Bills"}, []string{"studio.ui.main"}},
		{"with its family", []string{"studio.ui.bills", "studio.ui.main", "studio.ui.work"}, nil, []string{"-UI Bills", "-UI Main", "-UI Work"}, []string{"-Work add-on"}, []string{"-UI Main", "-UI Work"}, []string{"studio.ui.bills", "studio.ui.main", "studio.ui.work", "fan.workaddon"}},
		{"author.mod has no family", []string{"studio.other"}, nil, []string{"-Other"}, nil, nil, []string{"studio.other"}},
	} {
		w, err := e.App.PerfWithoutOf(app.PerfSideSpec{Without: c.without, Keep: c.keep})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(outNames(w.Asked), c.asked) || !slices.Equal(outNames(w.Needs), c.needs) || !slices.Equal(outNames(w.Family), c.family) || !slices.Equal(w.OutIDs(), c.out) {
			t.Errorf("%s: asked %v, needs %v, family %v, out %v", c.name, outNames(w.Asked), outNames(w.Needs), outNames(w.Family), w.OutIDs())
		}
	}
	if w, err := e.App.PerfWithoutOf(app.PerfSideSpec{Without: []string{"no.such"}}); err != nil || !slices.Equal(w.Gone, []string{"no.such"}) || len(w.OutIDs()) != 0 {
		t.Errorf("gone: %+v, %v", w, err)
	}
}

// TestRule19PerfWithoutRun: 19 §10.1: side B runs the same plan without the Mod, also when
// the save uses it, and no plan, list or history changes; the result is what the game gained
// beside what the Mod was charged.
func TestRule19PerfWithoutRun(t *testing.T) {
	t.Parallel()
	var ran []string
	tps := map[bool]float64{false: 200, true: 250}
	e := perfEnv(t, func(o app.LagOptions) (*app.LagResult, error) {
		out := len(o.Without) > 0
		ran = append(ran, o.Plan+" "+strings.Join(o.Without, ","))
		share := 0.5
		if out {
			share = 0
		}
		return perfResult(tps[out]+float64(len(ran)), share), nil
	})
	e.WriteSave("Colony.rws", testkit.SaveSpec{Game: "1.7.5028 rev893", Mods: []string{"ludeon.rimworld", "tester.calm", "tester.slow"}})
	before := e.MustRun("list") + e.MustRun("plan", "list")
	spec := app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Save: "Colony"}, B: app.PerfSideSpec{Without: []string{"Tester.Slow"}}, Times: 2, Deep: true}
	r, err := e.App.RunPerf(context.Background(), spec, app.PerfHooks{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"plan:Main ", "plan:Main tester.slow", "plan:Main tester.slow", "plan:Main "}; !slices.Equal(ran, want) {
		t.Errorf("ran %q", ran)
	}
	if after := e.MustRun("list") + e.MustRun("plan", "list"); after != before {
		t.Errorf("the lists changed:\n%s\n%s", before, after)
	}
	r, err = e.App.PerfReport(r.ID) // as kept
	if err != nil {
		t.Fatal(err)
	}
	if a, b := r.Sides[0], r.Sides[1]; len(a.Mods) != len(b.Mods)+1 || b.Plan != "Main" || len(b.Without) != 1 || b.Without[0].Name != "Slow Mod" {
		t.Errorf("sides %+v", r.Sides)
	}
	w := app.ComparePerf(r).Without
	if w == nil || !w.Charged || w.Share != 0.5 || w.TPS < 49 || w.TPS > 51 || w.SavedMs < 0.95 || w.SavedMs > 1 || w.ChargedMs < 2.4 || w.ChargedMs > 2.5 || w.Capped || len(w.Also)+len(w.Kept) != 0 {
		t.Errorf("result %+v", w)
	}
	// B near its target: it was held there, so it may have saved more
	tps[true] = 358
	if r, err = e.App.RunPerf(context.Background(), spec, app.PerfHooks{}); err != nil || !app.ComparePerf(r).Without.Capped {
		t.Errorf("at full speed: %v", err)
	}
	if s := e.App.PerfReports()[0]; !slices.Equal(s.Without, []string{"Slow Mod"}) {
		t.Errorf("summary %+v", s)
	}
}

// TestRule19PerfWithoutRefused: 19 §10.1: a Mod the list does not have, or one Archo Monitor
// goes with, is refused before anything starts.
func TestRule19PerfWithoutRefused(t *testing.T) {
	t.Parallel()
	e := perfEnv(t, func(app.LagOptions) (*app.LagResult, error) { t.Error("a run started"); return nil, nil })
	for id, want := range map[string]string{"no.such": "side B: plan:Main does not have no.such", app.MonitorPackage: "side B: Archo Monitor measures the test"} {
		_, err := e.App.RunPerf(context.Background(), app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Save: "Colony"}, B: app.PerfSideSpec{Without: []string{id}}}, app.PerfHooks{})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", id, err)
		}
	}
}

// TestRule19PerfMsIdle: 19 §10.1: a Mod's ms a tick is of the time the main thread worked: a
// game held at its full speed idles, and a share of its work is less than that of the time.
func TestRule19PerfMsIdle(t *testing.T) {
	t.Parallel()
	r := &app.PerfReport{Kind: app.PerfCompare, Sides: make([]app.PerfSide, 2)}
	for side, total := range []float64{12000, 6000} {
		p := perfResult(250, 0.5).Perf
		p.Stages[1].Seconds, p.Cost.TotalMs = 12, total
		r.Runs = append(r.Runs, app.PerfRun{Side: side, Perf: p})
	}
	for _, m := range app.ComparePerf(r).Mods {
		if m.ID == "tester.slow" && (m.A != 2 || m.B != 1) {
			t.Errorf("busy %v ms, idle half the time %v ms", m.A, m.B)
		}
	}
}

// TestRule19PerfWithoutCommand: 19 §10.1: `archo perf run --without` compares by itself, says
// beforehand what goes with the Mod, and prints what it saved beside what it was charged.
func TestRule19PerfWithoutCommand(t *testing.T) {
	t.Parallel()
	e := withoutEnv(t, func(o app.LagOptions) (*app.LagResult, error) {
		if len(o.Without) > 0 {
			return perfResult(250, 0), nil
		}
		return perfResult(200, 0.5), nil
	})
	out := e.MustRun("perf", "run", "Colony", "--without", "studio.ui.main", "--keep", "fan.workaddon", "--times", "2", "--estimate")
	for _, want := range []string{"4 runs", "studio.ui.work UI Work  needs it", "other parts of the same Mod", "UI Bills"} {
		if !strings.Contains(strings.ToLower(out), strings.ToLower(want)) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "Work add-on") {
		t.Errorf("a kept Mod goes:\n%s", out)
	}
	out = e.MustRun("perf", "run", "Colony", "--without", "tester.slow", "--times", "2", "--deep")
	for _, want := range []string{"without Slow Mod", "+50 ticks/s, -1.00 ms a tick at speed 3", "50.0% of the main thread's time, 2.50 ms a tick"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	spec := app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Save: "Colony"}, B: app.PerfSideSpec{Without: []string{"a.b", "c.d"}, Keep: []string{"e.f"}}}
	if got := strings.Join(app.PerfArgv(spec), " "); got != "perf run --compare --without=a.b --without=c.d --keep=e.f -- Colony" {
		t.Errorf("the window's command: %s", got)
	}
}

// TestRule19PerfWithoutSave: 19 §10.1: a save may use the Mods a side leaves out on purpose
// (any case, with _steam); any other Mod the list lacks is refused as in every test run, and
// only that one is named. Without left-out Mods nothing is let through.
func TestRule19PerfWithoutSave(t *testing.T) {
	t.Parallel()
	started := 0
	e := perfEnv(t, func(app.LagOptions) (*app.LagResult, error) { started++; return perfResult(200, 0.1), nil })
	compare := func(save string, without ...string) error {
		_, err := e.App.RunPerf(context.Background(), app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Save: save}, B: app.PerfSideSpec{Without: without}}, app.PerfHooks{})
		return err
	}
	e.WriteSave("Uses.rws", testkit.SaveSpec{Game: "1.7.5028 rev893", Mods: []string{"ludeon.rimworld", "Tester.Slow_steam"}})
	if err := compare("Uses", "tester.slow"); err != nil || started != 2 {
		t.Errorf("a Mod left out on purpose: %v, %d runs", err, started)
	}
	// the list itself lacks tester.slow: leaving another out lets nothing else through
	e.MustRun("disable", "pkg:tester.slow")
	e.WriteSave("Both.rws", testkit.SaveSpec{Game: "1.7.5028 rev893", Mods: []string{"ludeon.rimworld", "tester.slow", "tester.calm"}})
	started = 0
	for _, r := range []struct {
		name string
		err  error
	}{
		{"another missing one", compare("Both", "tester.calm")},
		{"none left out", func() error {
			_, err := e.App.AnalyzeLag(context.Background(), app.LagOptions{Save: "Uses"})
			return err
		}()},
	} {
		if r.err == nil || !strings.Contains(r.err.Error(), "uses 1 Mod the plan does not have") || !strings.Contains(strings.ToLower(r.err.Error()), "tester.slow") || strings.Contains(r.err.Error(), "tester.calm") || started != 0 {
			t.Errorf("%s: %v, %d runs", r.name, r.err, started)
		}
	}
}

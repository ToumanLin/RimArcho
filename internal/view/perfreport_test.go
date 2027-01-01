package view_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// newestReport is the page of the Game Config's newest single analysis; empty without one.
func newestReport(t *testing.T, a *app.App, st *app.LoadoutState) *view.PerfReport {
	t.Helper()
	last := a.LastLag(st.Ix.Env.ID)
	if last == nil {
		return &view.PerfReport{}
	}
	r, err := a.PerfReport(last.Report)
	if err != nil {
		t.Fatal(err)
	}
	return view.PerfPageOf(a, st, r, r.ID).One
}

// TestRule16PerfReport: 16 §2.4.1: Diagnostics › Performance reports shows the newest lag
// analysis in full. Its conclusions come first, each tied to its chart: the speed at speed 3
// against its target, without one 360 ticks per second (TestRule16PerfReportTarget; full from 90%, held back under 60%), stutter at 1x when 1
// frame in 100 takes over 50 ms, the Mod that takes 10% or more of the main thread, and a
// change of 10% or more at 3x since the analysis before. The main thread's time splits into
// Mods, the game, shared code and what was not timed, adding up to the whole; each Mod's
// bar splits into its Harmony patches and its own methods. Without method timing it says
// no Mod was timed and draws no split; before 1.7 or with no analysis it has no charts.
func TestRule16PerfReport(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "A"), testkit.Mod{PackageID: "tester.slow", Name: "Slow Mod", Author: "Tester"})
	e.WriteModsConfig("1.7.5028 rev893", "ludeon.rimworld", "tester.slow")
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893\n")
	e.AddEnv(false)
	e.MustRun("scan")
	report := func() *view.PerfReport {
		t.Helper()
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		return newestReport(t, e.App, ps.State)
	}
	if r := report(); len(r.Stages) != 0 || len(r.Conclusions) != 0 {
		t.Fatalf("nothing analysed: %+v", r)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	envID := ps.State.Ix.Env.ID
	keep := func(key string, r app.LagResult) {
		t.Helper()
		b, _ := json.Marshal(r)
		if err := e.App.Store.SetMeta(key+envID, string(b)); err != nil {
			t.Fatal(err)
		}
	}
	stages := func(tps3 float64) []logs.PerfStage {
		return []logs.PerfStage{
			{Speed: "Paused", FPS: 60, P50Ms: 16, P95Ms: 17, P99Ms: 18, MaxMs: 25},
			{Speed: "Normal", TPS: 60, FPS: 58, P50Ms: 16, P95Ms: 24, P99Ms: 70, MaxMs: 300},
			{Speed: "Superfast", TPS: tps3, FPS: 30, P50Ms: 30, P95Ms: 45, P99Ms: 90, MaxMs: 400},
		}
	}
	keep("lag-prev:", app.LagResult{EnvID: envID, Save: "Colony", At: time.Now().Add(-48 * time.Hour), Perf: &logs.PerfRecord{V: 1, Complete: true, Stages: stages(200)}})
	run := t.TempDir()
	if err := os.WriteFile(filepath.Join(run, "report.json"), []byte(`{"load_seconds": 95, "peak_memory_mb": 4096}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cost := &logs.PerfCost{TotalMs: 1250, MeasuredMs: 1000, ModsMs: 700, GameMs: 200, UnattributedMs: 100, ModCount: 7}
	cost.Mods = append(cost.Mods, logs.PerfModCost{ID: "Tester.Slow", Ms: 400, Share: 0.32, PatchMs: 300, Calls: 4000, Methods: 3, Top: "Slow.Tick"})
	for _, id := range []string{"b", "c", "d", "e", "f", "g"} {
		cost.Mods = append(cost.Mods, logs.PerfModCost{ID: "x." + id, Ms: 50, Share: 0.04})
	}
	keep("lag:", app.LagResult{EnvID: envID, Save: "Colony", At: time.Now(), RunDir: run, Perf: &logs.PerfRecord{V: 1, Deep: true, Complete: true, Mods: 2, Instrumented: 1556,
		Stages: stages(250), Cost: cost}})

	r := report()
	if r.Verdict != "warn" || len(r.Stages) != 3 || r.Stages[2].Key != "3x" || r.Stages[2].Target != 360 || r.Stages[0].Target != 0 {
		t.Fatalf("stages: %+v", r)
	}
	var of []string
	for _, c := range r.Conclusions {
		of = append(of, c.Level+":"+c.Of)
	}
	if got := strings.Join(of, " "); got != "warn:speed warn:frames warn:mods info:change" {
		t.Fatalf("conclusions %s: %+v", got, r.Conclusions)
	}
	if c := r.Conclusions[0].Text; c != "Speed 3 reaches 69% of full speed: 250 of 360 ticks per second" {
		t.Fatalf("speed: %q", c)
	}
	if c := r.Conclusions[2].Text; c != "Slow Mod takes 32% of the main thread's time" {
		t.Fatalf("mods: %q", c)
	}
	if c := r.Conclusions[3].Text; !strings.HasPrefix(c, "Speed 3 is 25% faster than on ") {
		t.Fatalf("change: %q", c)
	}
	sum := 0.0
	var keys []string
	for _, p := range r.Split {
		sum += p.Share
		keys = append(keys, p.Key)
	}
	if strings.Join(keys, " ") != "mods game shared untimed" || math.Abs(sum-1) > 1e-9 || math.Abs(r.Split[3].Share-0.2) > 1e-9 {
		t.Fatalf("split %+v", r.Split)
	}
	if len(r.Mods) != 7 || r.Others != 0 {
		t.Fatalf("mods %+v", r.Mods)
	}
	if m := r.Mods[0]; m.Name != "Slow Mod" || m.PatchPart != 0.75 || m.PerCallUs != 100 || m.Top != "Slow.Tick" {
		t.Fatalf("first Mod %+v", m)
	}
	facts := map[string]string{}
	for _, f := range r.Facts {
		facts[f.K] = f.V
	}
	if facts["Methods timed"] != "1,556" || facts["Loading"] == "" || facts["Peak memory"] == "" {
		t.Fatalf("facts %+v", r.Facts)
	}
	if r.Prev == nil || r.Prev.TPS["3x"] != 200 {
		t.Fatalf("prev %+v", r.Prev)
	}

	// light: no method timing, full speed, smooth frames
	light := stages(350)
	light[1].P95Ms, light[1].P99Ms = 17, 19
	for _, kept := range e.App.PerfReports() { // no analysis before this one
		if _, err := e.App.DeletePerf(kept.ID); err != nil {
			t.Fatal(err)
		}
	}
	keep("lag:", app.LagResult{EnvID: envID, Save: "Colony", At: time.Now(), Perf: &logs.PerfRecord{V: 1, Complete: true, Stages: light}})
	r = report()
	of = nil
	for _, c := range r.Conclusions {
		of = append(of, c.Level+":"+c.Of)
	}
	if got := strings.Join(of, " "); r.Verdict != "ok" || got != "ok:speed ok:frames info:mods" || len(r.Split) != 0 || len(r.Mods) != 0 || r.Prev != nil {
		t.Fatalf("light %s: %+v", got, r)
	}
}

// TestRule16PerfReportV2: 16 §2.4.1, 19 §10: with record v2 each speed shows its hitches and
// the GC; when hitches at speed 1 (else 3) were mostly GC pauses In short says how many and
// the longest pause; a Mod with 3 or more spikes is named with its slowest run, and listed
// even when it is not among the costliest; the Mods carry their spikes. A v1 record shows
// none of it (TestRule16PerfReport).
func TestRule16PerfReportV2(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "A"), testkit.Mod{PackageID: "tester.slow", Name: "Slow Mod", Author: "Tester"})
	e.WriteModsConfig("1.7.5028 rev893", "ludeon.rimworld", "tester.slow")
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893\n")
	e.AddEnv(false)
	e.MustRun("scan")
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	cost := &logs.PerfCost{TotalMs: 1000, MeasuredMs: 900, ModsMs: 600, GameMs: 250, UnattributedMs: 50, ModCount: 15}
	for i := range 14 {
		cost.Mods = append(cost.Mods, logs.PerfModCost{ID: fmt.Sprintf("x.m%02d", i), Ms: 40, Share: 0.04})
	}
	cost.Mods = append(cost.Mods, logs.PerfModCost{ID: "Tester.Slow", Ms: 2, Share: 0.002, Spikes: 9, MaxMs: 48.5, SpikeTop: "Slow.Rare"})
	gc := &logs.PerfGC{Count: 31, Gen2: 1, PauseMs: 180, MaxPauseMs: 96, Hitches: 3, AllocMBps: 212}
	r := app.LagResult{EnvID: ps.State.Ix.Env.ID, Save: "Colony", At: time.Now(), Perf: &logs.PerfRecord{V: 2, Deep: true, Complete: true, Cost: cost, Stages: []logs.PerfStage{
		{Speed: "Normal", TPS: 60, FPS: 58, P50Ms: 16, P95Ms: 18, P99Ms: 40, MaxMs: 120, Hitches: 5, GC: gc},
		{Speed: "Superfast", TPS: 350, FPS: 30, P50Ms: 30, P95Ms: 40, P99Ms: 45, MaxMs: 60, Hitches: 1, GC: &logs.PerfGC{Count: 40}},
	}}}
	b, _ := json.Marshal(r)
	if err := e.App.Store.SetMeta("lag:"+r.EnvID, string(b)); err != nil {
		t.Fatal(err)
	}
	rep := newestReport(t, e.App, ps.State)
	var texts []string
	for _, c := range rep.Conclusions {
		texts = append(texts, c.Level+":"+c.Of+":"+c.Text)
	}
	got := strings.Join(texts, "\n")
	for _, want := range []string{"warn:gc:Speed 1: 3 of 5 hitches were garbage collection pauses, the longest 96 ms", "warn:mods:Slow Mod spikes 9 times, its slowest run 49 ms"} {
		if !strings.Contains(got, want) {
			t.Fatalf("no %q in\n%s", want, got)
		}
	}
	if s := rep.Stages[0]; !s.HasGC || s.Hitches != 5 || s.GCHitches != 3 || s.GCCount != 31 || s.GCFull != 1 || s.GCMaxMs != 96 || s.HitchTip == "" {
		t.Fatalf("stage %+v", s)
	}
	last := rep.Mods[len(rep.Mods)-1]
	if len(rep.Mods) != view.PerfModsShown+1 || last.Name != "Slow Mod" || !last.HasSpikes || last.Spikes != 9 || !strings.Contains(last.Tip, "Slow.Rare") {
		t.Fatalf("mods %d, last %+v", len(rep.Mods), last)
	}
}

// TestRule16PerfReportV3: 16 §2.4.1, 19 §10: with record v3 each speed carries its frame
// history and a sentence counting the bars over 50 ms; the load to the menu is split into
// what came before Monitor, its timed steps and the rest (shares adding up to 1), its Mods
// named with each one's parts; a Mod taking a tenth of the load or more is a conclusion.
func TestRule16PerfReportV3(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "A"), testkit.Mod{PackageID: "tester.heavy", Name: "Heavy Mod", Author: "Tester"})
	e.WriteModsConfig("1.7.5028 rev893", "ludeon.rimworld", "tester.heavy")
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893\n")
	e.AddEnv(false)
	e.MustRun("scan")
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	load := &logs.PerfLoad{MenuMs: 100000, BeforeMs: 40000, ModCount: 30,
		Steps: []logs.PerfLoadStep{{Step: "LoadModXML()", Ms: 5000}, {Step: "CombineIntoUnifiedXML()", Ms: 1000}, {Step: "ApplyPatches()", Ms: 10000}, {Step: "ParseAndProcessXML()", Ms: 9000}, {Step: "Resolve references.", Ms: 5000}, {Step: "Static constructor calls", Ms: 20000}, {Step: "Load language metadata.", Ms: 4000}},
		Mods:  []logs.PerfLoadMod{{ID: "Tester.Heavy", Ms: 12000, XMLMs: 1000, PatchMs: 2000, DefsMs: 1000, StaticMs: 8000, Share: 0.12}}}
	r := app.LagResult{EnvID: ps.State.Ix.Env.ID, Save: "Colony", At: time.Now(), Perf: &logs.PerfRecord{V: 3, Complete: true, Load: load, Stages: []logs.PerfStage{
		{Speed: "Normal", TPS: 60, FPS: 60, P50Ms: 16, P95Ms: 17, P99Ms: 18, MaxMs: 90, Seconds: 12, HistoryStep: 3, History: []float64{17, 90, 17, 60}},
	}}}
	b, _ := json.Marshal(r)
	if err := e.App.Store.SetMeta("lag:"+r.EnvID, string(b)); err != nil {
		t.Fatal(err)
	}
	rep := newestReport(t, e.App, ps.State)
	if s := rep.Stages[0]; len(s.History) != 4 || s.HistoryStep != 3 || s.HistoryTip != "Speed 1: 12 seconds, each bar the slowest of 3 frames; 2 bars over 50 ms" {
		t.Fatalf("stage %+v", s)
	}
	l := rep.Load
	if l == nil || len(l.Parts) != 6 || !strings.Contains(l.Parts[5].Tip, "Load language metadata. 4 s") || l.ModCount != 30 || l.Others != 29 {
		t.Fatalf("load %+v", l)
	}
	sum := 0.0
	for _, p := range l.Parts {
		sum += p.Share
	}
	if want := map[string]float64{"before": .4, "xml": .06, "patches": .1, "defs": .14, "static": .2, "rest": .1}; math.Abs(sum-1) > 1e-9 || math.Abs(l.Parts[1].Share-want["xml"]) > 1e-9 || math.Abs(l.Parts[5].Share-want["rest"]) > 1e-9 {
		t.Fatalf("parts %+v", l.Parts)
	}
	if m := l.Mods[0]; m.Name != "Heavy Mod" || m.Parts != [5]float64{1.0 / 12, 2.0 / 12, 1.0 / 12, 8.0 / 12, 0} || !strings.Contains(m.Tip, "Static constructors 8000 ms") {
		t.Fatalf("mod %+v", m)
	}
	found := false
	for _, c := range rep.Conclusions {
		found = found || (c.Of == "load" && c.Level == "warn" && strings.HasPrefix(c.Text, "Heavy Mod takes 12% of loading: "))
	}
	if !found {
		t.Fatalf("no load conclusion in %+v", rep.Conclusions)
	}
}

// TestRule16PerfReportTarget: 16 §2.4.1, 19 §10 (GitHub #111): each speed is judged against
// the ticks per second the game aimed at (record v4), so a speed a Mod set to 150 and reached
// is full speed. The game's own doubled speed 3 while everyone sleeps is not asked for. An older record is judged by the game's own 60 and 360, unless the list has a
// Mod known to change the speeds (Smart Speed): its speeds are then not judged, and In short
// names that Mod and says to analyse again. The change since the analysis before is told
// only when both aimed at about the same speed. Can it run's card uses the same target.
func TestRule16PerfReportTarget(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	for _, c := range []struct {
		name, mod        string
		target1, target3 float64 // recorded; 0 an older record
		tps1, tps3       float64
		prev3            float64 // the earlier record's target, its speed 100 ticks per second
		full3            float64 // what the page and the card judge speed 3 by; 0 not judged
		verdict, want    string
		not              []string
	}{
		{"set by a Mod and reached", "sarg.smartspeed", 42, 150, 42, 149, 360, 150, "ok", "Speed 3 runs at full speed: 149 of 150 ticks per second", []string{"runs slow", "faster than on"}},
		{"set by a Mod and missed", "sarg.smartspeed", 42, 450, 30, 200, 450, 450, "bad", "Speed 3 is held back to 44% of full speed: 200 of 450 ticks per second|Even speed 1 runs slow: 30 of 42 ticks per second|Speed 3 is 100% faster than on", nil},
		{"the game's own boost while all sleep", "tester.other", 60, 720, 60, 400, 0, 360, "ok", "Speed 3 runs at full speed: 400 of 360 ticks per second", []string{"720"}},
		{"older record, the game's speeds", "tester.other", 0, 0, 42, 150, 0, 360, "bad", "Speed 3 is held back to 42% of full speed: 150 of 360 ticks per second|Even speed 1 runs slow: 42 of 60 ticks per second", nil},
		{"older record, a Mod changes them", "Sarg.SmartSpeed", 0, 0, 42, 150, 0, 0, "info", "Speed 3 ran at 150 ticks per second. Speed Mod changes the game's speeds", []string{"held back", "runs slow", "full speed", "360"}},
	} {
		e := testkit.New(t)
		e.WriteMod(filepath.Join(e.Game, "Mods", "A"), testkit.Mod{PackageID: c.mod, Name: "Speed Mod", Author: "Tester"})
		e.WriteModsConfig("1.7.5028 rev893", "ludeon.rimworld", strings.ToLower(c.mod))
		e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893\n")
		e.AddEnv(false)
		e.MustRun("scan")
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		keep := func(key string, at time.Time, s ...logs.PerfStage) {
			b, _ := json.Marshal(app.LagResult{EnvID: ps.State.Ix.Env.ID, Save: "Colony", At: at, Perf: &logs.PerfRecord{V: 4, Complete: true, Stages: s}})
			if err := e.App.Store.SetMeta(key+ps.State.Ix.Env.ID, string(b)); err != nil {
				t.Fatal(err)
			}
		}
		keep("lag-prev:", time.Now().Add(-48*time.Hour), logs.PerfStage{Speed: "Superfast", TPS: 100, FPS: 30, Target: c.prev3})
		keep("lag:", time.Now(), logs.PerfStage{Speed: "Normal", TPS: c.tps1, FPS: 60, Target: c.target1}, logs.PerfStage{Speed: "Superfast", TPS: c.tps3, FPS: 30, Target: c.target3})
		lag := view.BuildNeeds(e.App, ps.State, ps).Lag
		r := newestReport(t, e.App, ps.State)
		var texts []string
		for _, x := range r.Conclusions {
			texts = append(texts, x.Text)
		}
		got := strings.Join(texts, "\n")
		if r.Verdict != c.verdict || r.Stages[1].Level != c.verdict || r.Stages[1].Target != c.full3 || lag.Target != c.full3 {
			t.Errorf("%s: verdict %q, card target %v, stage %+v", c.name, r.Verdict, lag.Target, r.Stages[1])
		}
		for _, w := range strings.Split(c.want, "|") {
			if !strings.Contains(got, w) {
				t.Errorf("%s: no %q in\n%s", c.name, w, got)
			}
		}
		for _, n := range c.not {
			if strings.Contains(got+r.Stages[0].Tip+r.Stages[1].Tip, n) {
				t.Errorf("%s: %q in\n%s", c.name, n, got)
			}
		}
	}
}

// TestRule16PerfReportUnfinished: 16 §2.4.1, §2.4: an analysis that ended early says why in
// the window's language, on the page and on Can it run's card; Core has its name and is no
// Mod that takes too much of the load (VM V1 2026-12-23).
func TestRule16PerfReportUnfinished(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteModsConfig("1.7.5028 rev893", "ludeon.rimworld")
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893\n")
	e.AddEnv(false)
	e.MustRun("scan")
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	load := &logs.PerfLoad{MenuMs: 20000, BeforeMs: 9000, ModCount: 1, Mods: []logs.PerfLoadMod{{ID: "ludeon.rimworld", Ms: 2500, Share: 0.12}}}
	for reason, want := range map[string]string{
		"stuck waiting for ready frames 300 s after the map loaded": "The game was still not ready 300 s after the save loaded",
		"no save to load": "There was no save to load",
		"load failed":     "The save did not load",
		"analysis failed: NullReferenceException": "Archo Monitor's analysis failed (NullReferenceException)",
		"": "Archo Monitor stopped before every speed was measured",
	} {
		r := app.LagResult{EnvID: ps.State.Ix.Env.ID, Save: "Colony", At: time.Now(), Perf: &logs.PerfRecord{V: 3, Reason: reason, Load: load}}
		b, _ := json.Marshal(r)
		if err := e.App.Store.SetMeta("lag:"+r.EnvID, string(b)); err != nil {
			t.Fatal(err)
		}
		view.SetLang("zh")
		zh := view.BuildNeeds(e.App, ps.State, ps).Lag.Stopped
		view.SetLang("en")
		if zh == want || zh == "" {
			t.Errorf("%q in the Chinese window: %q", reason, zh)
		}
		lag := view.BuildNeeds(e.App, ps.State, ps).Lag
		rep := newestReport(t, e.App, ps.State)
		if rep.Incomplete != want || lag.Stopped != want {
			t.Errorf("%q: the page says %q, the card %q, want %q", reason, rep.Incomplete, lag.Stopped, want)
		}
		if rep.Load.Mods[0].Name != "Core" {
			t.Errorf("Core is named %q", rep.Load.Mods[0].Name)
		}
		for _, c := range rep.Conclusions {
			if c.Of == "load" {
				t.Errorf("Core is a conclusion: %+v", c)
			}
		}
	}
}

// TestPerfPageInNavigation: Performance reports is a sub-entry of Diagnostics, after its
// checks, with Diagnostics in its breadcrumb (16 §2.1).
func TestPerfPageInNavigation(t *testing.T) {
	view.SetLang("en")
	nav := view.Nav(0, nil, nil)
	kids := nav[0].Items[1].Kids
	if nav[0].Items[1].ID != view.PageNeeds || len(kids) != 2 || kids[0].ID != view.PageNeeds || kids[1].ID != view.PagePerf {
		t.Fatalf("Diagnostics' sub-entries %+v", kids)
	}
	path := view.NavPath(nav, view.PagePerf)
	if len(path) != 3 || path[1].Label != "Diagnostics" || path[2].Label != "Performance reports" {
		t.Fatalf("breadcrumb %+v", path)
	}
}

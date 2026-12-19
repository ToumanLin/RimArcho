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

// TestRule16PerfReport: 16 §2.4.1: Diagnostics › Game performance shows the newest lag
// analysis in full. Its conclusions come first, each tied to its chart: the speed at speed 3
// (6x) against 360 ticks per second (full from 90%, held back under 60%), stutter at 1x when 1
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
		return view.PerfReportOf(e.App, ps.State, view.BuildNeeds(e.App, ps.State, ps).Lag, "Colony")
	}
	if r := report(); r.Lag == nil || !r.Lag.Supported || r.Lag.Has || len(r.Stages) != 0 || len(r.Conclusions) != 0 {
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
	e.App.Store.SetMeta("lag-prev:"+envID, "")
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
	rep := view.PerfReportOf(e.App, ps.State, view.BuildNeeds(e.App, ps.State, ps).Lag, "Colony")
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

// TestPerfPageInNavigation: Game performance is a sub-entry of Diagnostics, after its
// checks, with Diagnostics in its breadcrumb (16 §2.1).
func TestPerfPageInNavigation(t *testing.T) {
	view.SetLang("en")
	nav := view.Nav(0, nil, nil)
	kids := nav[0].Items[1].Kids
	if nav[0].Items[1].ID != view.PageNeeds || len(kids) != 2 || kids[0].ID != view.PageNeeds || kids[1].ID != view.PagePerf {
		t.Fatalf("Diagnostics' sub-entries %+v", kids)
	}
	path := view.NavPath(nav, view.PagePerf)
	if len(path) != 3 || path[1].Label != "Diagnostics" || path[2].Label != "Game performance" {
		t.Fatalf("breadcrumb %+v", path)
	}
}

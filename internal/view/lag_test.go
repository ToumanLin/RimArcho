package view_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16LagCard: 16 §2.4 and 19 §10: Can it run's "What slows your game" card says
// before 1.7 why it cannot; on 1.7 with no analysis it has nothing; after one it shows 3x's
// ticks per second and at most five Mods, by name, with their share, and counts the rest.
func TestRule16LagCard(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "A"), testkit.Mod{PackageID: "tester.slow", Name: "Slow Mod", Author: "Tester"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.slow")
	e.AddEnv(false)
	e.MustRun("scan")
	lag := func() *view.LagView {
		t.Helper()
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		return view.BuildNeeds(e.App, ps.State, ps).Lag
	}
	if v := lag(); v == nil || v.Supported || v.Why == "" || v.Has {
		t.Fatalf("1.6: %+v", v)
	}

	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893\n")
	e.MustRun("scan")
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	envID := ps.State.Ix.Env.ID
	if v := lag(); v == nil || !v.Supported || v.Has {
		t.Fatalf("1.7, nothing analysed: %+v", v)
	}
	// before Analyse: what it does, its time (unknown without an earlier test run: no
	// number made up) and its limit; the steps; what closing RimArcho does (19 §10)
	if v := lag(); len(v.Steps) != 4 || v.Keep == "" || v.Expected != 0 || len(v.Plan) < 3 ||
		v.Plan[1].V != "As long as the game takes to load the save, then about 2 min of measuring (longer on a slow machine)." || v.Plan[2].V != "30 min, then the game is stopped." {
		t.Fatalf("1.7, the confirmation: %+v", v)
	}

	cost := &logs.PerfCost{TotalMs: 1000, ModsMs: 700, GameMs: 200, UnattributedMs: 100, ModCount: 7}
	cost.Mods = append(cost.Mods, logs.PerfModCost{ID: "Tester.Slow", Ms: 400, Share: 0.4, PatchMs: 300, Top: "Slow.Tick"})
	for _, id := range []string{"b", "c", "d", "e", "f", "g"} {
		cost.Mods = append(cost.Mods, logs.PerfModCost{ID: "x." + id, Ms: 50, Share: 0.05})
	}
	r := app.LagResult{EnvID: envID, Save: "Colony", At: time.Now(), Perf: &logs.PerfRecord{V: 1, Deep: true, Complete: true,
		Stages: []logs.PerfStage{{Speed: "Normal", TPS: 60, FPS: 60}, {Speed: "Superfast", TPS: 125, FPS: 33}}, Cost: cost}}
	b, _ := json.Marshal(r)
	if err := e.App.Store.SetMeta("lag:"+envID, string(b)); err != nil {
		t.Fatal(err)
	}
	v := lag()
	if v == nil || !v.Has || v.Save != "Colony" || v.TPS != 125 || v.FPS != 33 || !v.Deep || len(v.Mods) != view.LagShown || v.More != 2 {
		t.Fatalf("analysed: %+v", v)
	}
	if m := v.Mods[0]; m.Name != "Slow Mod" || m.Share != 0.4 || m.Top != "Slow.Tick" || !m.Patch {
		t.Fatalf("first Mod %+v", m)
	}
	if m := v.Mods[1]; m.Name != "x.b" || m.Patch {
		t.Fatalf("a Mod not in the list keeps its id: %+v", m)
	}
	// Mods that asked for Steam in vain: the card says that their time may differ (20 §2)
	if v.Steam != "" {
		t.Fatalf("no Mod asked for Steam: %q", v.Steam)
	}
	for want, mods := range map[string][]string{
		"Slow Mod asked for Steam, which the analysis runs without: its time may differ in your game": {"Slow Mod"},
		"2 Mods asked for Steam, which the analysis runs without: their time may differ in your game": {"Slow Mod", "Other"},
	} {
		r.SteamRefused = mods
		b, _ := json.Marshal(r)
		if err := e.App.Store.SetMeta("lag:"+envID, string(b)); err != nil {
			t.Fatal(err)
		}
		if v := lag(); v.Steam != want || (v.SteamTip != "") != (len(mods) > 1) {
			t.Fatalf("Steam line %q, tip %q", v.Steam, v.SteamTip)
		}
	}
	if got := view.RecordDoneText(&app.RecordResult{Windows: 3, SteamRefused: []string{"Slow Mod"}}); !strings.Contains(got, "1 Mod asked for Steam, which a recording runs without") {
		t.Fatalf("recording done: %q", got)
	}
}

// TestLagRunningProgress: a running analysis's bar follows its time against the expected
// one but never falls behind the steps it finished nor fills before the end; without an
// estimate it sits in the middle of its step. Its line says the step and the times.
func TestLagRunningProgress(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	for _, c := range []struct {
		n       int
		el, exp time.Duration
		want    float64
	}{
		{0, time.Minute, 4 * time.Minute, 0.25},
		{2, time.Minute, 4 * time.Minute, 0.5},
		{3, 10 * time.Minute, 4 * time.Minute, 0.95},
		{1, time.Minute, 0, 0.375},
	} {
		if got := view.LagFrac(c.n, c.el, c.exp); got != c.want {
			t.Errorf("LagFrac(%d, %s, %s) = %v, want %v", c.n, c.el, c.exp, got, c.want)
		}
	}
	if got, want := view.LagTaskPhase(app.LagLoad, "Colony", 85*time.Second, 4*time.Minute+10*time.Second), "Loading Colony  1 min 25 s of about 4 min"; got != want {
		t.Errorf("line %q, want %q", got, want)
	}
	if got, want := view.LagTaskPhase(app.LagStart, "Colony", 5*time.Second, 0), "Starting the game, hidden and offline  5 s so far"; got != want {
		t.Errorf("line %q, want %q", got, want)
	}
}

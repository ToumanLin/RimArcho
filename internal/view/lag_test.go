package view_test

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16LagCard: 16 §2.4 and 19 §10: Can it run's "what slows your game" card says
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
}

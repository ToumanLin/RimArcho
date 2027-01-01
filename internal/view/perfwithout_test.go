package view_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// withoutReport is perfCompare with side B as side A's list without Slow Mod.
func withoutReport(a, b []float64, ms float64) *app.PerfReport {
	r := perfCompare(a, b, [2]float64{ms, 0})
	r.Sides[1].Plan, r.Sides[1].Without = "Main", []app.PerfListMod{{ID: "x.slow", Name: "Slow Mod"}}
	return r
}

// TestRule16PerfWithoutAnswer: 16 §2.4.1: a comparison without a Mod answers its question
// first, in ticks per second and ms a tick, or says that no difference was found, by the rule
// of every comparison; beside it stands what the Mod was charged. That the Mod takes no time
// in B, and that the lists differ in it, is no finding; its new errors are no alarm.
func TestRule16PerfWithoutAnswer(t *testing.T) {
	e := testkit.New(t)
	for _, c := range []struct {
		name  string
		r     *app.PerfReport
		first string
		cost  []string
	}{
		{"faster", withoutReport([]float64{100, 101}, []float64{125, 126}, 4), "ok: Without Slow Mod: about 25 ticks/s faster, 1.98 ms less per tick", []string{"4.00 ms per tick", "1.98 ms per tick"}},
		{"no difference", withoutReport([]float64{100, 104}, []float64{101, 105}, 4), "ok: No difference found without Slow Mod", []string{"4.00 ms per tick", "No difference found"}},
		{"slower", withoutReport([]float64{125, 126}, []float64{100, 101}, 1), "bad: Without Slow Mod: about 25 ticks/s slower, 1.98 ms more per tick", []string{"1.00 ms per tick", "Nothing"}},
		{"one run", withoutReport([]float64{100}, []float64{125}, 4), "info: With one run on a side", nil},
	} {
		p := view.PerfPageOf(e.App, nil, c.r, "x")
		all := perfTexts(p)
		if !strings.HasPrefix(all, c.first) {
			t.Errorf("%s: %s", c.name, all)
		}
		for _, no := range []string{"takes less time in B", "The lists differ"} {
			if strings.Contains(all, no) {
				t.Errorf("%s: says %q: %s", c.name, no, all)
			}
		}
		if len(p.Compare.Cost) != len(c.cost) {
			t.Fatalf("%s: cost %+v", c.name, p.Compare.Cost)
		}
		for i, x := range p.Compare.Cost {
			if !strings.HasPrefix(x.Text, c.cost[i]) {
				t.Errorf("%s: cost %+v", c.name, x)
			}
		}
	}
	r := withoutReport([]float64{100, 101}, []float64{358, 359}, 4)
	for i := range r.Runs {
		if r.Runs[i].Side == 1 {
			r.Runs[i].Errors = []app.PerfError{{Key: "n", Class: "exception", Message: "no such def", Count: 1}}
			r.Runs[i].ErrorKeys = []string{"n"}
		}
	}
	p := view.PerfPageOf(e.App, nil, r, "x")
	all := perfTexts(p)
	for _, want := range []string{"info: 1 kind of error only without it", "your save is as it was", "so it may save more"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in %s", want, all)
		}
	}
	if b := p.Compare.B; b.Label != "Without Slow Mod" || !strings.Contains(b.Facts[1].V, "Without Slow Mod") {
		t.Errorf("side B %+v", b)
	}
}

// TestRule16PerfWithoutSetup: 16 §2.4.1: a Mod's row of a report made here leads to the setup
// of a comparison with and without it, which names what goes with it and what is no longer
// as the report had it; the Mods that go and the other parts can be ticked either way.
func TestRule16PerfWithoutSetup(t *testing.T) {
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893\n")
	for _, m := range []testkit.Mod{{PackageID: app.MonitorPackage, Name: "Archo Monitor"}, {PackageID: "s.ui.a", Name: "Part A", Author: "S"},
		{PackageID: "s.ui.b", Name: "Part B", Author: "S"}, {PackageID: "fan.more", Name: "More", Author: "F", Deps: []string{"s.ui.a"}}} {
		e.WriteMod(filepath.Join(e.Game, "Mods", m.Name), m)
	}
	e.WriteModsConfig("1.7.5028 rev893", "ludeon.rimworld", app.MonitorPackage, "s.ui.a", "s.ui.b", "fan.more")
	e.AddEnv(false)
	e.MustRun("scan")
	side := app.PerfSide{Save: "Colony", Plan: "default", Env: "main", Mods: []app.PerfListMod{{ID: "ludeon.rimworld"}, {ID: app.MonitorPackage}, {ID: "s.ui.a", Name: "Part A"}, {ID: "s.ui.b"}, {ID: "fan.more"}, {ID: "x.gone", Name: "Gone Mod"}}}
	from := &app.PerfReport{Sides: []app.PerfSide{side}}
	spec := app.PerfSpec{Kind: app.PerfCompare, A: app.PerfSideSpec{Plan: "plan:default"}, B: app.PerfSideSpec{Without: []string{"s.ui.a"}}}
	v, err := view.PerfWithoutOf(e.App, spec, from)
	if err != nil {
		t.Fatal(err)
	}
	if v.Ask != "How much faster without Part A?" || v.With != "5 Mods" || v.Out != "3 Mods" || v.Mod.Lib == "" || v.Rows[0].Mods[0].Lib == "" || len(v.Rows) != 1 || v.Rows[0].Name != "More" || !v.Rows[0].On || v.Rows[0].Named || v.Family == nil || v.Family.Name != "Part B" || v.Family.On || !v.Family.Named {
		t.Errorf("setup %+v, family %+v", v, v.Family)
	}
	if len(v.Notes) != 1 || !strings.HasPrefix(v.Notes[0], "The list has changed since this report") {
		t.Errorf("notes %q", v.Notes)
	}
	spec.B = app.PerfSideSpec{Without: []string{"s.ui.a", "s.ui.b"}, Keep: []string{"fan.more"}}
	if v, err = view.PerfWithoutOf(e.App, spec, nil); err != nil || !v.Family.On || v.Rows[0].On || len(v.Rows) != 1 || len(v.Notes) != 0 {
		t.Errorf("ticked the other way: %+v, %v", v, err)
	}
	spec.B = app.PerfSideSpec{Without: []string{"x.gone"}}
	if v, err = view.PerfWithoutOf(e.App, spec, from); err != nil || v.Ask != "" || v.Notes[len(v.Notes)-1] != "Gone Mod is not in this list" {
		t.Errorf("a Mod that is gone: %+v, %v", v, err)
	}

	r := perfCompare([]float64{100}, []float64{200}, [2]float64{4, 0})
	r.Kind, r.Sides, r.Runs, r.ID = app.PerfSingle, r.Sides[:1], r.Runs[:1], "20270101-100000"
	r.Runs[0].Perf.Cost.Mods = append(r.Runs[0].Perf.Cost.Mods, r.Runs[0].Perf.Cost.Mods[0])
	r.Runs[0].Perf.Cost.Mods[2].ID = app.MonitorPackage
	can := func() (out []string) {
		p := view.PerfPageOf(e.App, nil, r, r.ID)
		for _, m := range p.One.Mods {
			if m.CanLeave {
				out = append(out, m.ID)
			}
		}
		if p.One.ModsNote == "" || !strings.Contains(p.One.ModsTip, "can save less") {
			t.Errorf("the list does not say what a share includes: %q", p.One.ModsNote)
		}
		return out
	}
	if got := strings.Join(can(), " "); got != "x.calm x.slow" {
		t.Errorf("rows with the action: %q", got)
	}
	r.Opened = true // another computer's list
	if got := can(); len(got) != 0 {
		t.Errorf("an opened report offers %q", got)
	}
}

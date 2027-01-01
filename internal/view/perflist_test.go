package view_test

import (
	"encoding/json"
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

// perfCompare is a comparison whose sides ran at these speeds; every run times two Mods, of
// which slow takes slowMs[side] a tick.
func perfCompare(a, b []float64, slowMs [2]float64) *app.PerfReport {
	r := &app.PerfReport{Format: app.PerfFormat, Kind: app.PerfCompare, At: time.Date(2027, 1, 1, 14, 20, 0, 0, time.UTC), Times: max(len(a), len(b)), Deep: true,
		Sides: []app.PerfSide{
			{Save: "Colony", Plan: "Main", Env: "main", GameVersion: "1.7.5028", Mods: []app.PerfListMod{{ID: "x.calm", Name: "Calm Mod"}, {ID: "x.slow", Name: "Slow Mod"}}},
			{Save: "Colony", Plan: "Light", Env: "main", GameVersion: "1.7.5028", Mods: []app.PerfListMod{{ID: "x.calm", Name: "Calm Mod"}}}}}
	for side, v := range [][]float64{a, b} {
		for _, tps := range v {
			run := app.PerfRun{Side: side, At: r.At, Perf: &logs.PerfRecord{V: 4, Deep: true, Complete: true, Stages: []logs.PerfStage{{Speed: "Superfast", TPS: tps, FPS: 30, Target: 360}},
				Cost: &logs.PerfCost{TotalMs: 1000, ModsMs: 300, ModCount: 2, Mods: []logs.PerfModCost{{ID: "x.calm", Share: 0.01}}}}}
			if ms := slowMs[side]; ms > 0 {
				run.Perf.Cost.Mods = append(run.Perf.Cost.Mods, logs.PerfModCost{ID: "x.slow", Share: ms * tps / 1000})
				run.Errors = []app.PerfError{{Key: "k", Class: "exception", Message: "Slow broke", Count: 3, Mods: []string{"Slow Mod"}}}
				run.ErrorKeys = []string{"k"}
			}
			r.Runs = append(r.Runs, run)
		}
	}
	return r
}

// keepPerf puts r into the kept reports as an export opened here.
func keepPerf(t *testing.T, a *app.App, r *app.PerfReport) string {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "r.json")
	if err := os.WriteFile(f, b, 0o644); err != nil {
		t.Fatal(err)
	}
	k, err := a.OpenPerf(f)
	if err != nil {
		t.Fatal(err)
	}
	return k.ID
}

func perfTexts(p *view.PerfPage) string {
	var out []string
	for _, f := range p.Findings {
		out = append(out, f.Level+": "+f.Text+" | "+f.Note)
	}
	return strings.Join(out, "\n")
}

// TestRule16PerfComparePage: 16 §2.4.1, 19 §10.1: a comparison says "slower" or "faster" only
// when the sides' runs do not overlap, and why; with one run a side it says that it cannot
// tell noise from a change; errors only one side has and the Mods whose time changed follow
// the same rule; failed and missing runs are named.
func TestRule16PerfComparePage(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	a := testkit.New(t).App
	page := func(r *app.PerfReport) *view.PerfPage { return view.PerfPageOf(a, nil, r, "x") }

	p := page(perfCompare([]float64{100, 102, 101}, []float64{200, 202, 201}, [2]float64{3, 0}))
	got := perfTexts(p)
	for _, want := range []string{"ok: B is 99% faster at speed 3 | A 3, B 3 runs  the results do not overlap", "ok: Only A has 1 kind of error | Slow Mod  Slow broke", "ok: Slow Mod takes less time in B | −3.00 ms per tick", "info: The lists differ in 1 Mod | A +Slow Mod"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	c := p.Compare
	if c.A.Label != "Main" || c.B.Label != "Light" || len(c.Speeds) != 1 || c.Speeds[0].Result != "B 99% faster" || len(c.Speeds[0].A) != 3 || c.Speeds[0].B[1].At != 1 ||
		c.Mods[0].Name != "Slow Mod" || c.Mods[0].FracA != 1 || c.Mods[0].FracB != 0 || !strings.Contains(c.Mods[0].Tip, "B not in the list") || c.Errors[0].Runs != "3 of 3 runs" {
		t.Fatalf("charts %+v", c)
	}
	// the same Mod time and speeds that overlap: no change is claimed anywhere
	got = perfTexts(page(perfCompare([]float64{100, 130, 101}, []float64{120, 122, 121}, [2]float64{3, 3})))
	if !strings.HasPrefix(got, "ok: No difference found at speed 3 | ") || strings.Contains(got, "faster") || strings.Contains(got, "takes") {
		t.Errorf("overlapping runs:\n%s", got)
	}
	got = perfTexts(page(perfCompare([]float64{100}, []float64{57}, [2]float64{3, 9})))
	if !strings.HasPrefix(got, "info: With one run on a side, a change cannot be told from noise | This time B was 43% slower") || strings.Contains(got, "takes") {
		t.Errorf("one run a side:\n%s", got)
	}
	r := perfCompare([]float64{100, 101}, []float64{50, 51}, [2]float64{})
	r.Times = 3
	r.Runs = append(r.Runs, app.PerfRun{Side: 1, Error: "the game crashed"})
	p = page(r)
	if got = perfTexts(p); !strings.Contains(got, "bad: B is 50% slower at speed 3") || !strings.Contains(got, "warn: 1 run failed | the game crashed") || !strings.Contains(got, "info: Stopped after 5 of 6 runs") {
		t.Errorf("failed and stopped:\n%s", got)
	}
	if len(p.Runs) != 5 || p.Runs[4].Tag != "B" || !p.Runs[4].Failed || p.Runs[0].Failed {
		t.Errorf("run marks %+v", p.Runs)
	}
}

// TestRule16PerfList: the list has a row a report: what it compared, a bar for each side
// against the tallest, and its result by the same rule; a report without all its runs says
// how many it has.
func TestRule16PerfList(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	a := testkit.New(t).App
	r := perfCompare([]float64{100, 102}, []float64{200, 202}, [2]float64{})
	r.Name, r.Times = "Without Slow", 3
	keepPerf(t, a, r)
	g := perfCompare([]float64{300}, []float64{100}, [2]float64{})
	g.Kind, g.At = app.PerfGrowth, g.At.Add(time.Hour)
	g.Sides[1].Save = "Colony 2"
	keepPerf(t, a, g)
	l := view.PerfListOf(a, "1.7.5028")
	if !l.Supported || len(l.Rows) != 2 {
		t.Fatalf("list %+v", l)
	}
	if x := l.Rows[0]; x.Name != "Colony – Colony 2" || x.What != "2 saves" || x.Result != "Not enough runs" || len(x.Bars) != 2 || x.Bars[0].Frac != 1 {
		t.Errorf("growth row %+v", x)
	}
	if x := l.Rows[1]; x.Name != "Without Slow" || x.Sub != "Colony" || x.What != "Main / Light  4 of 6 runs" || x.Result != "B 99% faster" || x.Level != "ok" || !x.Opened {
		t.Errorf("comparison row %+v", x)
	}
	if l := view.PerfListOf(a, "1.6.4633"); l.Supported || l.Why == "" || len(l.Rows) != 2 {
		t.Errorf("on 1.6 the kept reports still show: %+v", l)
	}
}

// TestRule19PerfExports: the web page and the text hold no user name, path or Steam account
// of this computer, and the page escapes every text, has no script and nothing to load; both
// say what the report's page says.
func TestRule19PerfExports(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	a := testkit.New(t).App
	home, _ := os.UserHomeDir()
	user := filepath.Base(home)
	evil := `<script>alert(1)</script><img src="http://x.test/a.png" onerror=x>`
	for _, kind := range []string{app.PerfCompare, app.PerfGrowth, app.PerfSingle} {
		r := perfCompare([]float64{100, 102}, []float64{200, 202}, [2]float64{3, 0})
		r.Kind = kind
		if kind == app.PerfSingle {
			r.Sides, r.Runs = r.Sides[:1], r.Runs[:1]
		}
		r.Name = "For " + user + " " + evil
		r.Sides[0].Save, r.Sides[0].Plan, r.Sides[0].EnvID = evil, filepath.Join(home, "lists", "My list.rml"), "env-0123456789"
		r.Sides[0].Mods[1].Name = `Slow "Mod" </title>` + evil
		r.Runs[0].RunName = "20270101-000001"
		r.Runs[0].Errors[0].Message = "could not open " + filepath.Join(home, "AppData", "secret dir", "x.txt") + evil
		for _, format := range []string{"html", "text", "data"} {
			b, err := view.PerfExport(a, nil, r, format)
			if err != nil {
				t.Fatal(err)
			}
			s := string(b)
			for _, no := range []string{home, filepath.ToSlash(home), "AppData", "secret dir", "env-0123456789", "20270101-000001"} {
				if strings.Contains(s, no) {
					t.Errorf("%s %s holds %q", kind, format, no)
				}
			}
			if len(user) >= 5 && !strings.EqualFold(user, "administrator") && strings.Contains(strings.ToLower(s), strings.ToLower(user)) {
				t.Errorf("%s %s holds the user name", kind, format)
			}
			if format == "html" {
				if strings.Contains(s, "<script") || strings.Contains(s, "<img") || strings.Contains(s, "src=") && !strings.Contains(s, "src=&#34;") || strings.Contains(s, "ZgotmplZ") || !strings.Contains(s, "default-src 'none'") {
					t.Errorf("%s: the page is not inert:\n%s", kind, s)
				}
			}
			if format != "data" && kind == app.PerfCompare && (!strings.Contains(s, "B is 99% faster at speed 3") || !strings.Contains(s, "x.txt")) {
				t.Errorf("%s lacks the result:\n%s", format, s)
			}
		}
	}
	if _, err := view.PerfExport(a, nil, perfCompare([]float64{1}, []float64{1}, [2]float64{}), "exe"); err == nil {
		t.Error("an unknown format")
	}
}

// TestRule16PerfStoppedOneSide: 16 §2.4.1: a comparison stopped before its second side had a
// run keeps the first side's: the list and the speeds say that only one side has results, not
// that nothing was measured, and only that side has a report of its own.
func TestRule16PerfStoppedOneSide(t *testing.T) {
	e := testkit.New(t)
	r := perfCompare([]float64{214}, nil, [2]float64{4, 0})
	r.Times = 3
	p := view.PerfPageOf(e.App, nil, r, "x")
	if got := perfTexts(p); !strings.Contains(got, "Stopped after 1 of 6 runs") {
		t.Errorf("findings:\n%s", got)
	}
	if c := p.Compare; !c.A.Ran || c.B.Ran || len(c.Speeds) != 1 || len(c.Speeds[0].A) != 1 || c.Speeds[0].Result != "Results from one side only" {
		t.Errorf("comparison %+v", c)
	}
	keepPerf(t, e.App, r)
	if l := view.PerfListOf(e.App, "1.7.5028"); len(l.Rows) != 1 || l.Rows[0].Result != "Results from one side only" || l.Rows[0].Bars[0].Frac != 1 {
		t.Errorf("list %+v", l.Rows)
	}
}

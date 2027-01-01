package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// TestRule19PerfOverlap: 19 §10.1: something changed only when the two sides' runs do not
// overlap, from two runs a side, and by enough to matter; different targets do not compare.
func TestRule19PerfOverlap(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		a, b []float64
		want string
	}{
		{[]float64{100, 102, 98}, []float64{60, 62, 61}, "down"},
		{[]float64{60, 62, 61}, []float64{100, 102, 98}, "up"},
		{[]float64{100, 60, 98}, []float64{61, 62, 63}, "same"}, // one run of A among B's
		{[]float64{100, 101}, []float64{102, 103}, "same"},      // apart, but by 2%
		{[]float64{100}, []float64{10}, "unsure"},               // one run cannot tell
		{[]float64{100, 100, 100}, []float64{10}, "unsure"},     // nor one on one side
		{[]float64{100, 90}, []float64{90, 70}, "same"},         // they touch
		{nil, []float64{10, 11}, ""},                            // nothing measured
		{[]float64{100, 100, 100}, []float64{100, 100}, "same"},
	} {
		if got := perfVerdict(spans(c.a), spans(c.b), 0, perfLeastSpeed); got != c.want {
			t.Errorf("%v against %v: %q, want %q", c.a, c.b, got, c.want)
		}
	}
	run := func(side int, target float64) PerfRun {
		return PerfRun{Side: side, Perf: &logs.PerfRecord{Stages: []logs.PerfStage{{Speed: PerfSpeed3, TPS: target / 2, Target: target}}}}
	}
	r := &PerfReport{Kind: PerfCompare, Sides: make([]PerfSide, 2), Runs: []PerfRun{run(0, 360), run(0, 360), run(1, 720), run(1, 720)}}
	if c := ComparePerf(r).Speed(PerfSpeed3); c.Verdict != "target" {
		t.Errorf("two targets: %+v", c)
	}
	// a Mod under the record's costliest took at most the last one's time, not none
	if got := perfVerdict([]span{{0, 2}, {0, 2}}, []span{{1.5, 1.5}, {1.6, 1.6}}, perfLeastMs, perfLeastMod); got != "same" {
		t.Errorf("a Mod not listed on one side: %q", got)
	}
}

// TestRule19PerfOrder: sides take turns, forward then back.
func TestRule19PerfOrder(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		sides, times int
		want         []int
	}{{1, 1, []int{0}}, {2, 1, []int{0, 1}}, {2, 3, []int{0, 1, 1, 0, 0, 1}}, {3, 2, []int{0, 1, 2, 2, 1, 0}}} {
		if got := PerfOrder(c.sides, c.times); !slices.Equal(got, c.want) {
			t.Errorf("%d sides, %d times: %v", c.sides, c.times, got)
		}
	}
}

// TestRule19PerfTrend: with one run a save, four or more saves must go steadily one way;
// fewer cannot tell, and ups and downs are no trend. With two runs each, the first and the
// last save follow the rule.
func TestRule19PerfTrend(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		runs [][]float64
		want string
	}{
		{[][]float64{{58}, {54}, {47}, {39}, {31}}, "down"},
		{[][]float64{{58}, {54}, {55}, {39}, {31}}, "down"}, // one pair the other way of ten
		{[][]float64{{58}, {31}, {54}, {39}, {47}}, "same"},
		{[][]float64{{58}, {57.9}, {57.5}, {57}}, "same"}, // steady, but by 2%
		{[][]float64{{58}, {40}, {20}}, "unsure"},
		{[][]float64{{58, 57}, {30, 31}}, "down"},
		{[][]float64{{58, 30}, {31, 57}}, "same"},
		{[][]float64{{58}}, ""},
	} {
		r := &PerfReport{Kind: PerfGrowth}
		for i, v := range c.runs {
			r.Sides = append(r.Sides, PerfSide{})
			for _, x := range v {
				r.Runs = append(r.Runs, PerfRun{Side: i, Perf: &logs.PerfRecord{Stages: []logs.PerfStage{{Speed: PerfSpeed3, TPS: x}}}})
			}
		}
		if got := TrendPerf(r).Verdict; got != c.want {
			t.Errorf("%v: %q, want %q", c.runs, got, c.want)
		}
	}
}

// secretReport has the user's name, paths and the Steam account wherever a text can be.
func secretReport() *PerfReport {
	const p = `C:\Users\Kira Lowell\AppData\LocalLow\Ludeon Studios\RimWorld by Ludeon Studios\Saves\Colony.rws`
	return &PerfReport{Format: PerfFormat, ID: "20270101-000000", Kind: PerfCompare, Name: "kira lowell's list", At: time.Unix(1_700_000_000, 0), Times: 1,
		Sides: []PerfSide{{Save: "Colony of Kira Lowell", Plan: "Main", Env: `D:\Games\Rim World`, EnvID: "env-secret", Mods: []PerfListMod{{ID: "kiralow.mod", Name: "Kiralow's Mod"}}}, {Save: "B", Plan: "P", Env: "main"}},
		Runs: []PerfRun{
			{Side: 0, RunName: "20270101-000001", ErrorKeys: []string{"aa"}, SteamRefused: []string{"Mod by kira_steam"}, Perf: &logs.PerfRecord{V: 4, Save: p, Reason: "stopped at " + p + ", sadly", Stages: []logs.PerfStage{{Speed: PerfSpeed3, TPS: 10}}},
				Errors: []PerfError{{Key: "aa", Class: "exception", Message: `Could not read D:\SteamLibrary\steamapps\workshop\content\294100\2009463077\About\About.xml: denied for KIRA LOWELL (76561198000000001)`, Mods: []string{"A"}},
					{Key: "ab", Message: `\\nas\kira share\mods\x.dll and /home/kiralow/.config/unity3d/Player.log and file:///C:/Users/kiralow/x.txt`}}},
			{Side: 1, Error: `the lag analysis did not run: see C:\Users\Kira Lowell\AppData\Roaming\RimArcho\tests\e\runs\1\Player.log`},
		}}
}

// secretApp is an App on a computer whose user is Kira Lowell (folder kiralow). Not for
// parallel tests: the user is a package variable.
func secretApp(t *testing.T) *App {
	t.Helper()
	old := localUser
	localUser = func() (string, []string) { return `C:\Users\kiralow`, []string{"kiralow", "Kira Lowell", ""} }
	t.Cleanup(func() { localUser = old })
	a, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	a.SteamSignedIn = func() (string, bool) { return "kira_steam", true }
	a.SteamSignedInID = func() uint64 { return 76561198000000001 }
	a.Loc = time.UTC
	return a
}

// secrets are what no export may hold.
var secrets = []string{"kira", "lowell", "env-secret", "Ludeon Studios", "AppData", "SteamLibrary", "steamapps", "294100", "Games", `C:\`, `C:/`, `D:\`, "/home", `\\nas`, "share", "76561198000000001", "20270101-000001", "rws"}

// TestRule19PerfExportPrivate: an exported report holds no Windows user name, no file path
// (a file keeps its own name), no Steam account and nothing of this RimArcho's folders; the
// kept report is untouched.
func TestRule19PerfExportPrivate(t *testing.T) {
	a := secretApp(t)
	r := secretReport()
	before, _ := json.Marshal(r)
	b, err := a.PerfData(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range append(secrets[:len(secrets)-1:len(secrets)-1], "Colony.rw"+"s\\") {
		if strings.Contains(strings.ToLower(string(b)), strings.ToLower(s)) {
			t.Errorf("the data file holds %q:\n%s", s, b)
		}
	}
	if !strings.Contains(string(b), "About.xml: denied") {
		t.Errorf("a file's own name went too:\n%s", b)
	}
	if after, _ := json.Marshal(r); string(after) != string(before) {
		t.Error("the report itself changed")
	}
	if n := a.PerfFileName(r, PerfFileExt); strings.Contains(strings.ToLower(n), "kira") || !strings.HasSuffix(n, " 2023-11-14.archoperf.json") || strings.ContainsAny(n, `<>:"/\|?*`) {
		t.Errorf("file name %q", n)
	}
	// ordinary names as words stay: a user called Core hides no Mod
	localUser = func() (string, []string) { return `C:\Users\Core`, []string{"Core", "li"} }
	clean := a.perfRedactor()
	for in, want := range map[string]string{
		"Core: Reliable lights, List of li": "Core: Reliable lights, List of <user>",
		`at C:\Users\Core\x y\z.cs:12`:      "at <path>/z.cs:12",
		"Defs/Things/Gun.xml and 1/2":       "Defs/Things/Gun.xml and 1/2",
		`see C:\Users\Core`:                 "see <path>",
	} {
		if got := clean(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// TestRule19PerfOpenFile: an exported data file opens in another RimArcho as an opened report
// with the same figures, once however often it is opened, and is never the newest analysis.
func TestRule19PerfOpenFile(t *testing.T) {
	a := secretApp(t)
	b, err := a.PerfData(secretReport())
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "x"+PerfFileExt)
	if err := a.WritePerfExport(file, b); err != nil {
		t.Fatal(err)
	}
	r, err := a.OpenPerf(file)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Opened || r.Pinned || r.ID == "" || len(r.Runs) != 2 || r.Runs[0].Perf.Stages[0].TPS != 10 || r.Runs[0].Errors[0].Count != 0 {
		t.Fatalf("opened %+v", r)
	}
	again, err := a.OpenPerf(file)
	if err != nil || again.ID != r.ID || len(a.PerfReports()) != 1 {
		t.Fatalf("opened twice: %v, %d reports", err, len(a.PerfReports()))
	}
	if a.LastLag("") != nil {
		t.Fatal("an opened report became the newest analysis")
	}
}

// TestRule19PerfHostileFiles: a file is refused when it is no report, of another version,
// too large, has unknown fields, something behind it, or sides, runs, lists and numbers out
// of range; what it opens with is cleaned of control and direction characters. A refused file
// leaves nothing in the list.
func TestRule19PerfHostileFiles(t *testing.T) {
	a := secretApp(t)
	good := func() map[string]any {
		b, _ := a.PerfData(secretReport())
		m := map[string]any{}
		_ = json.Unmarshal(b, &m)
		return m
	}
	open := func(b []byte) error {
		file := filepath.Join(t.TempDir(), "f.json")
		if err := os.WriteFile(file, b, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := a.OpenPerf(file)
		return err
	}
	edit := func(f func(m map[string]any)) []byte {
		m := good()
		f(m)
		b, _ := json.Marshal(m)
		return b
	}
	run := func(m map[string]any, i int) map[string]any { return m["runs"].([]any)[i].(map[string]any) }
	side := func(m map[string]any) map[string]any { return m["sides"].([]any)[0].(map[string]any) }
	plain, _ := json.Marshal(good())
	for name, b := range map[string][]byte{
		"empty":             nil,
		"not JSON":          []byte("<html>"),
		"another JSON":      []byte(`{"a":1}`),
		"an array":          []byte(`[1]`),
		"newer":             edit(func(m map[string]any) { m["rimarcho_perf_report"] = 2 }),
		"unknown field":     edit(func(m map[string]any) { m["script"] = "x" }),
		"something behind":  append(slices.Clone(plain), []byte(`{"x":1}`)...),
		"cut off":           plain[:len(plain)-10],
		"no runs":           edit(func(m map[string]any) { m["runs"] = []any{} }),
		"kind":              edit(func(m map[string]any) { m["kind"] = "<img>" }),
		"side out of range": edit(func(m map[string]any) { run(m, 0)["side"] = 7 }),
		"negative side":     edit(func(m map[string]any) { run(m, 0)["side"] = -1 }),
		"times":             edit(func(m map[string]any) { m["times"] = 1e6 }),
		"run without both":  edit(func(m map[string]any) { delete(run(m, 1), "error") }),
		"huge number":       edit(func(m map[string]any) { run(m, 0)["load_seconds"] = 1e300 }),
		"year":              edit(func(m map[string]any) { m["at"] = "9999-01-01T00:00:00Z" }),
		"long list":         edit(func(m map[string]any) { side(m)["mods"] = make([]map[string]string, perfMaxList+1) }),
		"many errors":       edit(func(m map[string]any) { run(m, 0)["error_keys"] = make([]string, perfMaxPart+1) }),
		"too large":         []byte(`{"rimarcho_perf_report":1,"name":"` + strings.Repeat("x", perfFileMax) + `"}`),
		"deep":              []byte(strings.Repeat("[", 200_000)),
	} {
		if err := open(b); err == nil {
			t.Errorf("%s: opened", name)
		} else if !strings.Contains(err.Error(), ErrPerfFile.Error()) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if l := a.PerfReports(); len(l) != 0 {
		t.Fatalf("refused files left %d reports", len(l))
	}
	err := open(edit(func(m map[string]any) {
		m["name"], m["id"], m["pinned"] = "a\x1b[31mb\u202ec\nd"+strings.Repeat("n", 200), "../../x", true
		side(m)["save"] = strings.Repeat("s", perfMaxString+5)
		run(m, 0)["load_seconds"] = -5
	}))
	l := a.PerfReports()
	if err != nil || len(l) != 1 {
		t.Fatalf("a strange but valid file: %v, %d", err, len(l))
	}
	r, _ := a.PerfReport(l[0].ID)
	if !strings.HasPrefix(r.Name, "a[31mbc dnnn") || len(r.Name) != perfNameMax || r.Pinned || len(r.Sides[0].Save) != perfMaxString || r.Runs[0].LoadSeconds != 0 {
		t.Fatalf("cleaned %q, pinned %v, save %d, load %v", r.Name, r.Pinned, len(r.Sides[0].Save), r.Runs[0].LoadSeconds)
	}
}

// 19 §10.1: a report names a save as the saves page does, without RimSaves' folder.
func TestRule19PerfSaveName(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"Ashfall#§#Landing v1.2": "Landing v1.2", "Autosave-3": "Autosave-3", "Fort 1.5": "Fort 1.5"} {
		if got := lagReport(&LagResult{Save: in}).Sides[0].Save; got != want {
			t.Errorf("%q is named %q, want %q", in, got, want)
		}
	}
}

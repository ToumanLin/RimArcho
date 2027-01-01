package view_test

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// defsEnv is a home with an enabled Mod and a disabled one, each with one Def file, and
// whether its game runs.
func defsEnv(t *testing.T, game *app.GameRun) *testkit.Env {
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Mod{PackageID: "secretauthor.enabled", Name: "Enabled Secret", Files: map[string]string{
		"Defs/HiddenFolder/HiddenFile.xml": `<Defs><ThingDef><defName>Target</defName></ThingDef></Defs>`}})
	e.AddWorkshop("1002", testkit.Mod{PackageID: "secretauthor.disabled", Name: "Disabled Secret", Files: map[string]string{
		"Defs/HiddenToo.xml": `<Defs><ThingDef><defName>Other</defName></ThingDef></Defs>`}})
	e.WriteModsConfig("1.6", "ludeon.rimworld", "secretauthor.enabled")
	e.AddEnv(false)
	e.MustRun("scan")
	e.App.Ops.SetOrigin(oplog.GUI)
	e.App.GameProbe = func(string) *app.GameRun { return game }
	return e
}

// preview is the report of e's newest check: its text and what it says.
func preview(t *testing.T, e *testkit.Env) (string, feedback.Timings) {
	t.Helper()
	e.App.Store.SetMeta("feedback:timings_at", "")
	p := view.SlowCheckOf(e.App, &app.CheckClock{Began: e.App.Now().Add(-time.Second)}, 40*time.Second)
	if p == nil {
		t.Fatal("no prompt")
	}
	var tm feedback.Timings
	if err := json.Unmarshal([]byte(p.Preview), &tm); err != nil {
		t.Fatal(err, p.Preview)
	}
	return p.Preview, tm
}

// A real check's report breaks the defs phase down, first with the disabled Mod read from
// its files, then from the cache; what is shown is what is sent, and the new fields are
// numbers and yes, no or unknown.
func TestSlowCheckDefs(t *testing.T) {
	relay := stubRelay(t, true)
	e := defsEnv(t, &app.GameRun{PID: 42, Exe: "RimWorldWin64.exe"})
	e.MustRun("analyze")
	body, tm := preview(t, e)
	d := tm.Defs
	if d == nil || d.Disabled == nil || d.Disabled.Files != 1 || d.Disabled.Bytes == 0 || d.Lookups == 0 || d.Enabled.Files == 0 || d.Enabled.Dirs < 2 || d.Enabled.Failed != 0 {
		t.Fatalf("first check: %s", body)
	}
	// the disabled Mods' steps run beside the later phases: only the wait for them is in ms
	if s := d.Steps; s.Folders+s.DLLs+s.List+s.Files+s.Waited+s.Other != d.Ms || s.Other < 0 {
		t.Errorf("the steps do not add up to ms: %+v", d)
	}
	if tm.Run.GameAtStart != "yes" || tm.Run.GameSeen != "yes" {
		t.Errorf("run %+v", tm.Run)
	}
	i, j := strings.Index(body, `  "defs": {`), strings.Index(body, `  "patches": {`)
	if i < 0 || j < i {
		t.Fatalf("no defs before patches: %s", body)
	}
	line := regexp.MustCompile(`^ *("[a-z0-9_]+": (\d+|\{),?|\},?)$`)
	for _, l := range strings.Split(strings.TrimSpace(body[i:j]), "\n") {
		if !line.MatchString(l) {
			t.Errorf("a defs line is more than a name and a number: %q", l)
		}
	}
	for _, s := range []string{"secretauthor", "Secret", "Hidden", "RimWorldWin64"} { // these Mods have no patch or DLL to be named for
		if strings.Contains(body, s) {
			t.Errorf("%q in %s", s, body)
		}
	}
	if err := view.SendSlowCheck(e.App, body); err != nil {
		t.Fatal(err)
	}
	if got := relay.sent(); len(got) != 1 || got[0] != body {
		t.Errorf("sent %q, shown %q", got, body)
	}

	e.App.GameProbe = func(string) *app.GameRun { return nil }
	e.MustRun("analyze")
	body, tm = preview(t, e)
	if d := tm.Defs; d == nil || d.Disabled != nil || d.Lookups == 0 || tm.Run.ModsCached != d.Lookups {
		t.Errorf("second check: %s", body)
	}
	if tm.Run.GameAtStart != "no" || tm.Run.GameSeen != "no" {
		t.Errorf("run %+v", tm.Run)
	}
	if strings.Contains(body, `"disabled"`) {
		t.Errorf("zeros for disabled Mods that were not read: %s", body)
	}
}

// A report stored before 1.1.8 shows as it did, without invented zeros or answers; a
// measured zero shows as 0.
func TestSlowCheckOldReport(t *testing.T) {
	stubRelay(t, true)
	e := defsEnv(t, nil)
	e.MustRun("analyze")
	rows, _ := e.App.Ops.Recent(oplog.Query{Op: oplog.Check, Limit: 1})
	rep, ok := e.App.CheckReportOf(rows[0].ID)
	if !ok {
		t.Fatal("no report")
	}
	store := func(drop bool, set map[string]any) {
		b, _ := json.Marshal(rep)
		var m map[string]any
		json.Unmarshal(b, &m)
		if drop {
			for _, k := range []string{"defs", "cpu_ms", "slept_ms", "game_at_start", "game_seen"} {
				delete(m, k)
			}
		}
		for k, v := range set {
			m[k] = v
		}
		b, _ = json.Marshal(m)
		if err := e.App.Store.SetMeta("check:report", string(b)); err != nil {
			t.Fatal(err)
		}
	}
	store(true, nil)
	body, tm := preview(t, e)
	if tm.Run == nil || tm.Run.List != "new" || tm.Patches == nil || tm.Harmony == nil || tm.Defs != nil {
		t.Errorf("an old report: %s", body)
	}
	for _, k := range []string{`"defs": {`, "cpu_ms", "slept_ms", "game_at_start", "game_seen"} {
		if strings.Contains(body, k) {
			t.Errorf("%s in an old report: %s", k, body)
		}
	}
	store(true, map[string]any{"slept_ms": 0, "cpu_ms": 0, "game_seen": "unknown", "game_at_start": "unknown"})
	body, _ = preview(t, e)
	for _, s := range []string{`"slept_ms": 0`, `"cpu_ms": 0`, `"game_at_start": "unknown"`, `"game_seen": "unknown"`} {
		if !strings.Contains(body, s) {
			t.Errorf("no %s: %s", s, body)
		}
	}
}

// 16 §2.14 "Slow checks": the report tells processor, memory and disk apart (the share of
// the time its threads ran, page faults), says how long the check had normal priority, and
// carries the newest build of the log's reference index, which no check's time has.
func TestRule16SlowCheckMachineAndIndex(t *testing.T) {
	e := defsEnv(t, nil)
	e.MustRun("analyze")
	body, tm := preview(t, e)
	r := tm.Run
	if r.Faults == nil || *r.Faults <= 0 || r.HardFaults == nil || *r.HardFaults > *r.Faults || r.Threads <= 0 {
		t.Errorf("run %s", body)
	}
	if r.RanPct != nil && (*r.RanPct < 0 || *r.RanPct > 100) {
		t.Errorf("ran %d %%", *r.RanPct)
	}
	if r.NormalMs != nil || tm.Index != nil {
		t.Errorf("a priority nobody followed, or an index nobody built: %s", body)
	}
	if _, err := e.App.BuildRefIndex(); err != nil {
		t.Fatal(err)
	}
	_, tm = preview(t, e)
	if tm.Index == nil || tm.Index.Files == 0 || tm.Index.Read == 0 || tm.Index.CPUMs == nil {
		t.Fatalf("index %+v", tm.Index)
	}
	first := *tm.Index
	if _, err := e.App.BuildRefIndex(); err != nil { // it is there: nothing is built
		t.Fatal(err)
	}
	if _, tm = preview(t, e); tm.Index == nil || tm.Index.Read != first.Read || tm.Index.Ms != first.Ms {
		t.Errorf("reading the index counted as a build: %+v, then %+v", first, tm.Index)
	}
}

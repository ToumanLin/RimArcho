package app_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule05Problems returns the problems of code (List, Ignored and the rest).
func rule05Problems(t *testing.T, e *testkit.Env, code string) []*app.Problem {
	t.Helper()
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []*app.Problem
	for _, p := range ps.All() {
		if p.Code == code {
			out = append(out, p)
		}
	}
	return out
}

// 05 §4.3 pkg.duplicate-installed: several installed copies of one packageId, at most one
// enabled, are one info finding; `archo swap` is suggested only when one copy is enabled;
// Archo Monitor's copies are left out.
func TestRule05DuplicateInstalledSwapOnlyWhenEnabled(t *testing.T) {
	e := setup(t, false)
	e.AddWorkshop("9401", testkit.Sample("tester.dup", "Dup"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "DupLocal"), testkit.Sample("tester.dup", "Dup"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	scanNow(t, e)
	ps := rule05Problems(t, e, "pkg.duplicate-installed")
	if len(ps) != 1 || len(ps[0].Suggestions) != 0 {
		t.Fatalf("none enabled: %+v", ps)
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.dup")
	scanNow(t, e)
	ps = rule05Problems(t, e, "pkg.duplicate-installed")
	if len(ps) != 1 || len(ps[0].Suggestions) != 1 || !strings.HasPrefix(ps[0].Suggestions[0], "archo swap ") {
		t.Errorf("one enabled: %+v", ps)
	}
	// Archo Monitor's copies are not reported
	e.AddWorkshop("9402", testkit.Sample(app.MonitorPackage, "Archo Monitor"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "MonitorLocal"), testkit.Sample(app.MonitorPackage, "Archo Monitor"))
	scanNow(t, e)
	for _, p := range rule05Problems(t, e, "pkg.duplicate-installed") {
		if strings.Contains(p.Claim, app.MonitorPackage) {
			t.Errorf("Monitor copies reported: %s", p.Claim)
		}
	}
}

// 05 §3 "On-demand declarations": the declaration layer is cached in-process by
// Store.ChangeKey, the environment and ModsConfig.xml's size and time: a list the game wrote
// is read again with nothing else changed, and reading it stores nothing.
func TestRule05DeclarationCacheFollowsModsConfig(t *testing.T) {
	e := setup(t, false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "A"), testkit.Sample("tester.a", "A"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a")
	scanNow(t, e)
	enabled := func() bool {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		return st.File != nil && slices.Contains(st.File.Active, "tester.a")
	}
	if !enabled() {
		t.Fatal("tester.a is not in ModsConfig.xml as read")
	}
	key := e.App.Store.ChangeKey()
	if !enabled() || e.App.Store.ChangeKey() != key {
		t.Fatal("a second read changed the store")
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	later := time.Now().Add(time.Minute)
	os.Chtimes(e.ModsConfig, later, later)
	if enabled() {
		t.Error("the list the game wrote was not read again")
	}
}

// 05 §3 "On demand": mod, status and problems --no-analyze use stored results only; problems
// without it rebuilds the stale analysis.
func TestRule05OnlyContentRequestsAnalyze(t *testing.T) {
	e := setup(t, false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "A"), testkit.Sample("tester.a", "A"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a")
	scanNow(t, e)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	game := st.Ix.Env.GameID
	ran := func() bool {
		t.Helper()
		a, err := e.App.Store.NewestAnalysis(game)
		if err != nil {
			t.Fatal(err)
		}
		return a != nil
	}
	e.MustRun("mod", "pkg:tester.a")
	e.MustRun("status")
	e.MustRun("problems", "--no-analyze")
	if ran() {
		t.Fatal("mod, status or problems --no-analyze ran the analysis")
	}
	e.MustRun("problems")
	if !ran() {
		t.Error("problems did not rebuild the analysis")
	}
}

// 05 §4.4 "Between checks": a stored run that did not mark guarded operations (no
// Stats.Guards, an older analyzer) gives no quick target-inactive findings after a list edit.
func TestRule05QuickFindingsNeedGuardMarks(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	lib := testkit.Sample("tester.lib", "Lib")
	lib.Files["Defs/Lib.xml"] = "<Defs><ThingDef><defName>Lib_Gun</defName></ThingDef></Defs>\n"
	delete(lib.Files, "Patches/lib.xml")
	open := testkit.Sample("tester.open", "Open")
	open.Files["Patches/Open.xml"] = `<Patch><Operation Class="PatchOperationAdd"><xpath>Defs/ThingDef[defName="Lib_Gun"]</xpath><value><description>x</description></value></Operation></Patch>`
	delete(open.Files, "Patches/open.xml")
	e.WriteMod(filepath.Join(e.Game, "Mods", "Lib"), lib)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Open"), open)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lib", "tester.open")
	scanNow(t, e)
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	quick := func() int {
		t.Helper()
		n := 0
		for _, p := range rule05Problems(t, e, "patch.no-match") {
			if strings.HasPrefix(p.Key, "quick|") {
				n++
			}
		}
		return n
	}
	if _, err := e.App.Store.DB.Exec(`UPDATE analysis SET stats=json_remove(stats,'$.Guards')`); err != nil {
		t.Fatal(err)
	}
	e.MustRun("disable", "pkg:tester.lib")
	if n := quick(); n != 0 {
		t.Errorf("%d quick findings from a run without guard marks", n)
	}
	if _, err := e.App.Store.DB.Exec(`UPDATE analysis SET stats=json_set(stats,'$.Guards',json('true'))`); err != nil {
		t.Fatal(err)
	}
	if n := quick(); n == 0 {
		t.Error("no quick finding from a run with guard marks")
	}
}

// 05 §5.7 "Storage": archo scan removes reports unused for 90 days only after a complete
// scan; a scan cut short by its budget leaves them.
func TestRule05SecurityPruneOnlyAfterCompleteScan(t *testing.T) {
	e := stuckHome(t, 3)
	g := newGate(t)
	slow := filepath.Join("3200001", "Assemblies", "B.dll")
	readHook(t, func(p string) {
		if strings.HasSuffix(p, slow) {
			g.wait()
		}
	})
	old := filepath.Join(e.App.Home, "cache", "security", "mod", "rule05-old.json")
	e.WriteFile(old, "{}")
	at := time.Now().Add(-100 * 24 * time.Hour)
	os.Chtimes(old, at, at)
	within(t, "the scan", func() {
		if _, left, err := e.App.SecurityScanLibrary(time.Second); err != nil || left == 0 {
			t.Errorf("left %d, %v", left, err)
		}
	})
	if _, err := os.Stat(old); err != nil {
		t.Fatal("an unused report was removed after a scan cut short")
	}
	g.open()
	if _, left, err := e.App.SecurityScanLibrary(0); err != nil || left != 0 {
		t.Fatalf("left %d, %v", left, err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("an unused report survived a complete scan")
	}
}

// 05 §6 C11: switching between two plans with different enabled sets analyses each once; the
// second return to either reuses its stored analysis.
func TestRule05PlanSwitchReusesAnalysis(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	runs := 0
	inner := e.App.AnalyzeRunner
	e.App.AnalyzeRunner = func(env *app.App, p func(string)) error { runs++; return inner(env, p) }
	e.MustRun("problems")
	e.MustRun("plan", "new", "Other", "--from", "current")
	e.MustRun("plan", "use", "Other")
	e.MustRun("disable", "pkg:tester.modc")
	e.MustRun("problems")
	if runs != 2 {
		t.Fatalf("%d analysis runs for two plans, want 2", runs)
	}
	for range 2 {
		e.MustRun("plan", "use", "default")
		e.MustRun("problems")
		e.MustRun("plan", "use", "Other")
		e.MustRun("problems")
	}
	if runs != 2 {
		t.Errorf("switching back and forth ran the analysis again: %d runs", runs)
	}
}

// 05 §3 "Included Instances": a disabled Instance joins the analysis only when the list could
// load it: a Workshop folder Steam no longer lists, a folder whose About.xml is disabled and a
// second copy of an enabled packageId leave the AnalysisKey as it was.
func TestRule05AnalysisLeavesOutWhatCannotLoad(t *testing.T) {
	e := testkit.New(t)
	def := map[string]string{"Defs/A.xml": `<Defs><ThingDef><defName>A</defName></ThingDef></Defs>`}
	e.AddWorkshop("9311", testkit.Mod{PackageID: "test.r05a", Name: "R05 A", Files: def})
	e.WriteModsConfig("1.6", "ludeon.rimworld", "test.r05a")
	e.AddEnv(false)
	e.MustRun("scan")
	key := func() string {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		return e.App.AnalysisKey(st, "")
	}
	k := key()
	for _, c := range []struct {
		name string
		add  func()
	}{
		{"an unsubscribed Workshop folder", func() {
			e.AddWorkshop("9312", testkit.Mod{PackageID: "test.r05residue", Name: "Residue", Files: def})
			e.Unsubscribe("9312")
		}},
		{"a folder with About.xml disabled", func() {
			dir := filepath.Join(e.Game, "Mods", "Off")
			e.WriteMod(dir, testkit.Mod{PackageID: "test.r05off", Name: "Off", Files: def})
			if err := os.Rename(filepath.Join(dir, "About", "About.xml"), filepath.Join(dir, "About", "About.xml.disabled")); err != nil {
				t.Fatal(err)
			}
		}},
		{"a second copy of an enabled packageId", func() {
			e.AddWorkshop("9313", testkit.Mod{PackageID: "test.r05a", Name: "R05 A copy", Files: def})
		}},
	} {
		c.add()
		e.MustRun("scan")
		if got := key(); got != k {
			t.Errorf("%s changed the key", c.name)
			k = got
		}
	}
	e.AddWorkshop("9314", testkit.Mod{PackageID: "test.r05b", Name: "R05 B", Files: def})
	e.MustRun("scan")
	if key() == k {
		t.Error("a disabled Mod the list could load left the key as it was")
	}
}

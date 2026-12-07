package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/corpus"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 05 §4.3 official.core-missing: a list with no Core entry is an error whose subject is the
// installed Core, fixed by archo sort first and then archo enable <Core> --at 1.
func TestRule05W3FCoreMissingNamesInstalledCore(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Mod{PackageID: "tester.a", Name: "A"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("plan", "new", "no-core")
	e.MustRun("plan", "use", "no-core")
	e.MustRun("enable", "pkg:tester.a")
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var core *app.Problem
	for _, p := range ps.List {
		if p.Code == app.CodeCoreMissing {
			core = p
		}
	}
	if core == nil {
		t.Fatal("no official.core-missing")
	}
	if len(core.Subjects) != 1 || !strings.HasPrefix(core.Subjects[0], "@{") || core.Subjects[0] == "pkg:ludeon.rimworld" {
		t.Errorf("subjects %v, want the installed Core", core.Subjects)
	}
	if len(core.Suggestions) != 2 || core.Suggestions[0] != "archo sort" || core.Suggestions[1] != "archo enable "+core.Subjects[0]+" --at 1" {
		t.Errorf("suggestions %q", core.Suggestions)
	}
}

// 05 §4.2: a grouped ignore whose later ref has vanished applies the valid refs and then
// reports the vanished one.
func TestRule05W3FGroupedIgnoreAppliesValidRefsFirst(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Needy"), testkit.Mod{PackageID: "tester.needy", Name: "Needy", Author: "Tester", Deps: []string{"tester.absent"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.needy")
	scanNow(t, e)
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var ref string
	for _, p := range ps.List {
		if p.Code == "dep.missing" {
			ref = p.Ref
		}
	}
	if ref == "" {
		t.Fatal("no dep.missing")
	}
	if _, err := e.App.IgnoreProblems([]string{ref, "p:000000"}); err == nil {
		t.Fatal("the vanished ref was not reported")
	}
	after, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range after.Ignored {
		if p.Ref == ref {
			return
		}
	}
	t.Fatal("the valid ref was not ignored")
}

// 05 §4.3: the link findings' severities: mods.link-dangling, mods.link-check-failed and
// mods.link-recovery are errors; mods.link-foreign and mods.link-occupied are warnings.
func TestRule05W3FLinkFindingSeverities(t *testing.T) {
	t.Parallel()
	for code, want := range map[string]string{
		app.CodeLinkDangling: "error", app.CodeLinkUnknown: "error", app.CodeLinkRecovery: "error",
		app.CodeLinkForeign: "warning", app.CodeLinkOccupied: "warning",
	} {
		l := &app.GameLink{Code: code, Path: filepath.Join(t.TempDir(), "Mods", "x")}
		if got := l.Finding().Severity; got != want {
			t.Errorf("%s: %s, want %s", code, got, want)
		}
	}
}

// 05 §4.6: source B is every Monitor version folder's Corpus/corpus.json.gz, not only the
// newest Monitor's: an older Monitor folder holding newer data is the data in use.
func TestRule05W3FEveryMonitorFolderIsASource(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	writeCorpus(t, e, filepath.Join(e.App.MonitorDir(), "ArchoMonitor-0.12.0"), "2026-W47")
	writeCorpus(t, e, filepath.Join(e.App.MonitorDir(), "ArchoMonitor-0.11.0"), "2026-W50")
	if ch := e.App.Corpus(); ch.Origin != corpus.Monitor || ch.Data != "2026-W50" || ch.Label != "ArchoMonitor-0.11.0" {
		t.Fatalf("the older Monitor folder's newer data was not chosen: %+v", ch.Summarize())
	}
}

// 05 §4.5: version.unsupported folds into one row per game version that carries the highest
// severity of the folded findings: a warning when one Mod stops at the previous minor.
func TestRule05W3FVersionRowTakesHighestSeverity(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	prev := testkit.Sample("tester.prev", "Prev")
	prev.Supported = []string{"1.4", "1.5"}
	older := testkit.Sample("tester.older", "Older")
	older.Supported = []string{"1.3", "1.4"}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Prev"), prev)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Older"), older)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.prev", "tester.older")
	scanNow(t, e)
	out := e.MustRun("problems")
	if !strings.Contains(out, "warning version.unsupported  2 enabled mods do not list 1.6 (1 list 1.5, 1 older only)") {
		t.Errorf("the folded row is not a warning:\n%s", out)
	}
	if strings.Count(out, "version.unsupported  ") != 1 {
		t.Errorf("not one row:\n%s", out)
	}
}

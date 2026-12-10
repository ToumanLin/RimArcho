package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// 20 §2 "Self-checks": only issues a run without Mods does not have are reported, each named
// for the Mod whose def it is (none for an official def a Mod's patch changed); without a
// baseline or an answer, the check says why instead of listing anything.
func TestRule20SelfCheckReportsOnlyNewIssues(t *testing.T) {
	st := &LoadoutState{Ix: &Index{ByID: map[string]*store.Mod{"m1": {ID: "m1", PackageID: "tester.bad", Name: "Bad Mod"}}}}
	st.List = loadout.List{{Instance: "m1"}}
	issue := func(pkg string, official bool, def string) gametest.SelfCheckIssue {
		return gametest.SelfCheckIssue{PackageID: pkg, Official: official, DefType: "ThingDef", Def: def, Field: "costList[0]", Issue: "count 0"}
	}
	core := issue("ludeon.rimworld", true, "Wall")
	patched := issue("ludeon.rimworld", true, "Door")
	own := issue("tester.bad", false, "Widget")
	sc := &gametest.SelfCheck{Issues: []gametest.SelfCheckIssue{core, patched, own}, Total: 3}
	got := newSelfIssues(st, sc, map[string]bool{core.Key(): true}, nil)
	if got.NewTotal != 2 || got.Baseline != 1 || len(got.New) != 2 || got.New[0].Mod != "" || got.New[1].Mod != "Bad Mod" || got.New[1].Def != "ThingDef Widget" {
		t.Fatalf("self-check %+v", got)
	}
	if got := newSelfIssues(st, sc, nil, errors.New("timeout")); got.Error == "" || got.NewTotal != 0 {
		t.Fatalf("without a baseline: %+v", got)
	}
	if got := newSelfIssues(st, nil, nil, nil); got.Error == "" {
		t.Fatalf("without an answer: %+v", got)
	}
}

// 20 §2 "Evidence": the steps a run passed, and the first that failed: a run whose hook
// refused the game stops at offline; a map run with new self-check issues fails there.
func TestRule20EvidenceNamesFailedStep(t *testing.T) {
	c := &testRunSetup{mode: "map"}
	r := &TestRunReport{Status: "offline-failed", Evidence: &TestRunEvidence{}}
	testRunEvidence(r, &gametest.Result{Status: "offline-failed", Phase: "loading", Offline: &gametest.OfflineEvidence{Hook: "failed", Error: "no SteamManager"}}, c)
	if r.Evidence.FailedStep != "offline" || len(r.Evidence.Steps) != 2 {
		t.Fatalf("refused: %+v", r.Evidence)
	}
	no := false
	r = &TestRunReport{Status: "map", Evidence: &TestRunEvidence{}, SelfCheck: &TestRunSelfCheck{NewTotal: 1}}
	testRunEvidence(r, &gametest.Result{Status: "map", Phase: "new", Desktop: "d", Screenshots: []string{"s.png"},
		Offline: &gametest.OfflineEvidence{Hook: "patched", SteamSkipped: true, SteamInitialized: &no}}, c)
	ev := r.Evidence
	if ev.FailedStep != "self-check" || ev.Window != "hidden" || len(ev.Screens) != 1 || !ev.Steps[1].OK {
		t.Fatalf("map run: %+v", ev)
	}
	if v := r.Verdict(); !strings.Contains(v, "1 new self-check issue") {
		t.Fatalf("verdict %q", v)
	}
}

// TestRule20SaveRunTimeoutFailsPlayNotLoad: 20 §2 "Evidence": a save run whose save loaded
// and played until its time ran out fails its play step, not "load save" (Linux re-check
// 2026-12-10); one that never got to the save fails the load. A lag analysis's play step and
// timeout name the analysis, not the internal tick count it plays to.
func TestRule20SaveRunTimeoutFailsPlayNotLoad(t *testing.T) {
	c := &testRunSetup{mode: "save"}
	r := &TestRunReport{Status: "timeout", Ticks: 4000, Evidence: &TestRunEvidence{}}
	testRunEvidence(r, &gametest.Result{Status: "timeout", Phase: "save"}, c)
	if r.Evidence.FailedStep != "play 4000 ticks" {
		t.Fatalf("loaded, then out of time: failed step %q, steps %+v", r.Evidence.FailedStep, r.Evidence.Steps)
	}
	r = &TestRunReport{Status: "timeout", Ticks: 4000, Evidence: &TestRunEvidence{}}
	testRunEvidence(r, &gametest.Result{Status: "timeout", Phase: "menu"}, c)
	if r.Evidence.FailedStep != "load save" {
		t.Fatalf("never loaded: failed step %q", r.Evidence.FailedStep)
	}
	r = &TestRunReport{Status: "timeout", Ticks: lagTicks, Phase: "save", TimeoutSeconds: 600, Evidence: &TestRunEvidence{}}
	testRunEvidence(r, &gametest.Result{Status: "timeout", Phase: "save"}, c)
	why := testRunNotTested(r, "save")
	if r.Evidence.FailedStep != "lag analysis" || strings.Contains(why, "100000000") || !strings.HasPrefix(why, "the game did not reach the end of the lag analysis on the loaded save within 600 s") {
		t.Fatalf("lag run: failed step %q, reason %q", r.Evidence.FailedStep, why)
	}
}

package app_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule06LogKeepsItsRunsAttribution: 06 §4: a log attributed while its run's list was
// current keeps that attribution once another list is current or the list was edited: its
// errors happened with the run's list, so a list that never ran does not re-attribute them
// (VM round W1 2026-12-11: the Monitor tab named VM Slow Patch, then Core with "this operation
// does not fail now" after `archo plan use` of another list). Back on the run's list unchanged,
// the log is attributed as before.
func TestRule06LogKeepsItsRunsAttribution(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture() // plan:default launched; Compat's patch on Lib_Gun fails without Lib
	e.MustRun("analyze")
	patch := func() (*app.LogReport, string) {
		t.Helper()
		r, err := e.App.AnalyzeLog(e.UserData + "/Player.log")
		if err != nil {
			t.Fatal(err)
		}
		for _, lc := range r.Clusters {
			if lc.Class == logs.ClassPatchFailed {
				var roles []string
				for _, at := range lc.Attr {
					roles = append(roles, at.Instance+" "+string(at.Role))
				}
				return r, strings.Join(slices.Concat(roles, lc.Details), "\n")
			}
		}
		t.Fatalf("no failed patch in %+v", r.Clusters)
		return nil, ""
	}
	r, own := patch()
	if !r.RunOwn || strings.Contains(own, "does not fail now") {
		t.Fatalf("the run's own list: own %v\n%s", r.RunOwn, own)
	}

	// another list, where Lib is enabled and the patch would not fail
	if _, err := e.App.NewPlan("other", "current"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.UsePlan("other"); err != nil {
		t.Fatal(err)
	}
	e.MustRun("enable", "pkg:tester.lib")
	e.MustRun("analyze")
	if _, got := patch(); got != own {
		t.Errorf("on another list the failed patch reads\n%s\nwant the run's\n%s", got, own)
	}
}

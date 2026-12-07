package view_test

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// rule18Fastest builds the page model a few times and returns the fastest build, so a
// busy host does not fail a threshold that a quiet one meets by two orders of magnitude.
func rule18Fastest(build func()) time.Duration {
	best := time.Duration(1<<63 - 1)
	for range 3 {
		start := time.Now()
		build()
		best = min(best, time.Since(start))
	}
	return best
}

// 18 §2 "Can it run: missing parent-template summary": with 100 Mods of 5 missing
// parent templates each, Can it run's page model builds in under 50 ms (baseline
// 1.76 ms, 2026-10-28, Ryzen 9 7950X, BenchmarkParentNeeds).
func TestRule18ParentTemplateSummaryUnder50ms(t *testing.T) {
	e := testkit.New(t)
	for i := range 100 {
		e.AddWorkshop(fmt.Sprint(1000+i), testkit.Mod{PackageID: fmt.Sprintf("test.mod%d", i), Name: fmt.Sprintf("Mod %d", i)})
	}
	e.AddEnv(false)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	ps := &app.ProblemSet{State: st}
	for _, m := range st.Ix.Mods {
		if m.PackageID == "ludeon.rimworld" {
			continue
		}
		for j := range 5 {
			ps.List = append(ps.List, &app.Problem{Ref: fmt.Sprintf("p:%06x", len(ps.List)), Finding: &finding.Finding{Code: "def.parent-missing", Severity: finding.Error, Subjects: []string{finding.Inst(m.ID)}, Claim: fmt.Sprintf(`PawnKindDef Pawn%d inherits ParentName="Base", which no loaded def has as its Name (after patches)`, j), Evidence: []finding.Evidence{{Source: finding.Declared, Text: "Defs/X.xml:1"}}}})
		}
	}
	if n := view.BuildNeeds(e.App, st, ps); n.Count == 0 {
		t.Fatal("no Can it run items from 500 missing parents")
	}
	if d := rule18Fastest(func() { view.BuildNeeds(e.App, st, ps) }); d > rule18Limit(50*time.Millisecond) {
		t.Fatalf("Can it run with 500 missing parent templates took %v, the target is under 50 ms", d)
	}
}

// 18 §2 "Identity questions: page model with comparison row summaries": with 67 stored
// identity questions, Can it run's page model builds in at most 200 ms (baseline 1.92 ms
// with 1,354 Mods, 2026-10-28, Ryzen 9 7950X, BenchmarkIdentityQuestionPage1354). The
// test scans 400 Mods instead of 1,354 to stay fast; the questions are the cost.
func TestRule18IdentityQuestionPageUnder200ms(t *testing.T) {
	e := testkit.New(t)
	for n := range 400 {
		name := fmt.Sprintf("Mod %04d", n)
		e.WriteMod(filepath.Join(e.Game, "Mods", name), testkit.Mod{PackageID: fmt.Sprintf("tester.mod%d", n), Name: name})
	}
	e.AddEnv(false)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var candidate string
	for _, m := range st.Ix.Mods {
		if m.Name == "Mod 0000" {
			candidate = m.ID
		}
	}
	count := 0
	for _, m := range st.Ix.Mods {
		if m.ID == candidate || count == 67 {
			continue
		}
		if _, err := e.App.Store.DB.Exec(`INSERT INTO identity_question(game_id,scan_id,instance_id,observation_snapshot_id,candidate_instance_id,score,summary) VALUES(?,1,?,?,?,1,'{"Available":true,"Common":4,"NewFiles":4,"PreviousFiles":4,"Differences":7}')`, st.Ix.Env.ID, m.ID, m.SnapID, candidate); err != nil {
			t.Fatal(err)
		}
		count++
	}
	ps := &app.ProblemSet{}
	if n := view.BuildNeeds(e.App, st, ps); n.Count != 67 {
		t.Fatalf("questions=%d", n.Count)
	}
	if d := rule18Fastest(func() { view.BuildNeeds(e.App, st, ps) }); d > rule18Limit(200*time.Millisecond) {
		t.Fatalf("Can it run with 67 identity questions over 400 Mods took %v, the target is 200 ms", d)
	}
}

// rule18Limit widens a threshold under the race detector, as timingLimit does.
func rule18Limit(d time.Duration) time.Duration { return timingLimit(d) }

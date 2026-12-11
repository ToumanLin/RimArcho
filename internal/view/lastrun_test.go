package view

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

func runProblem(code, severity, claim, confidence string) *app.Problem {
	return &app.Problem{Finding: &finding.Finding{Code: "log." + code, Severity: severity, Claim: claim, Confidence: confidence}, Log: &app.LogRun{Path: "synthetic/Player-prev.log"}}
}

func TestLastRunPhaseSummary(t *testing.T) {
	defer SetLang("en")
	p := runProblem("texture-missing", finding.Warning, "log:E1 x8: Could not load Texture2D at 'Things/Empty'", finding.Certain)
	p.Key = "texture"
	p.Log.Phases = map[string][]logs.PhaseCount{"texture": {{Phase: logs.LoadingPhase, Count: 2}, {Phase: &logs.Phase{Name: "save"}, Count: 2},
		{Phase: &logs.Phase{Name: "play"}, Count: 3}, {Phase: &logs.Phase{Name: "menu"}, Count: 1}}}
	// The run loaded one save (Monitor's mark names it) and played it.
	p.Log.Marks = []*logs.Phase{{Name: "menu"}, {Name: "save", Save: "Ashfall#§#Landing.rws"}, {Name: "play"}, {Name: "menu"}}
	for _, lang := range []string{"en", "zh"} {
		SetLang(lang)
		ns := lastRunNeeds("Alpha Props", []*app.Problem{p}, "09:50", true)
		// Three blocks: starting the game (loading and the menu), loading the save, playing it.
		if len(ns) != 3 || ns[0].Phase != "start" || ns[1].Phase != "load" || ns[2].Phase != "play" {
			t.Fatalf("%+v", ns)
		}
		for _, n := range ns {
			if strings.Contains(n.Text, n.PhaseHeading) {
				t.Fatal("phase repeated in item")
			}
			if n.Actions[0].Cluster != "E1" {
				t.Fatal("cluster link lost")
			}
		}
		if lang == "en" && (ns[0].Title != "Alpha Props — 3 warnings" || ns[0].PhaseHeading != "errors when the game last started" ||
			ns[1].PhaseHeading != "errors when Landing was last loaded" || ns[2].PhaseHeading != "errors when Landing was last played") {
			t.Fatalf("%+v", ns)
		}
		if lang == "zh" && (ns[0].Title != "Alpha Props — 3 个警告" || ns[0].PhaseHeading != "上次启动时的报错" ||
			ns[1].PhaseHeading != "上次载入 Landing 时的报错" || ns[2].PhaseHeading != "上次游玩 Landing 时的报错") {
			t.Fatalf("%+v", ns)
		}
	}
	if logCount(p) != 8 {
		t.Fatal("phase summary mutated the original finding")
	}
}

func TestLastRunSummary(t *testing.T) {
	defer SetLang("en")
	for _, lang := range []string{"en", "zh"} {
		SetLang(lang)
		p := runProblem("texture-missing", finding.Warning, "log:E209 x8: Could not load Texture2D at 'Things/Building/ModCompat/Empty' for def 'Example'", finding.Likely)
		n := lastRunNeed("Alpha Props", []*app.Problem{p}, "10:00", true)
		title, why := "Alpha Props — 8 warnings", "missing textures (Things/Building/ModCompat/Empty)"
		if lang == "zh" {
			title, why = "Alpha Props — 8 个警告", "贴图缺失（Things/Building/ModCompat/Empty）"
		}
		if n.Title != title || n.Why != why {
			t.Fatalf("%s: %+v", lang, n)
		}
		if strings.Count(n.Text, "Alpha Props") != 1 || strings.Contains(n.Evidence.Source, "8") {
			t.Fatalf("repeated facts: %+v", n)
		}
		a := n.Actions[0]
		if a.Kind != ActGameLog || a.Cluster != "E209" || a.LogPath != p.Log.Path {
			t.Fatalf("action: %+v", a)
		}
	}
	SetLang("en")
	ps := []*app.Problem{
		runProblem("texture-missing", finding.Warning, "log:E1 x8: Could not load Texture2D at '纹理/Empty'", finding.Certain),
		runProblem("xref-missing", finding.Error, "log:E2 x3: Could not resolve cross-reference", finding.Possible),
		runProblem("xml-load", finding.Error, "log:E3 x2: XML error", finding.Likely),
	}
	n := lastRunNeed("Alpha", ps, "", true)
	if n.Title != "Alpha — 5 errors, 8 warnings" || n.Why != "missing textures ×8 (纹理/Empty); missing references ×3; 2 other messages; source not confirmed" {
		t.Fatalf("mixed: %+v", n)
	}
	// the GUI's count bar (16 §7 principle 9): the kinds the sentence names, the rest as
	// "other", the total of all, and the sentence as its name
	if c := n.Counts; c == nil || c.N != 13 || len(c.Parts) != 3 || c.Parts[0] != (BarCount{"texture-missing", 8}) || c.Parts[2] != (BarCount{"other", 2}) || c.Text != n.Why {
		t.Fatalf("counts: %+v", n.Counts)
	}
	n = lastRunNeed("unknown source", ps, "", false)
	if n.Actions[0].Cluster != "" || strings.Contains(n.Why, "source not confirmed") {
		t.Fatalf("unattributed: %+v", n)
	}
}

// The Launch page's "last game  N errors" adds up the errors the last-run items name; it
// said "2 errors" for two items holding 69 (VM 2026-11-22, 16 §2.1).
func TestLastRunErrorsAddsTheItemsErrors(t *testing.T) {
	defer SetLang("en")
	SetLang("en")
	many := lastRunNeed("SSR", []*app.Problem{
		runProblem("xml-load", finding.Error, "log:E5 x60: XML error", finding.Likely),
		runProblem("xref-missing", finding.Error, "log:E6 x8: Could not resolve cross-reference", finding.Likely),
		runProblem("texture-missing", finding.Warning, "log:E7 x30: Could not load Texture2D at 'a'", finding.Likely),
	}, "", true)
	one := lastRunNeed("unknown source", []*app.Problem{runProblem("exception", finding.Error, "log:E1 x1: boom", finding.Possible)}, "", false)
	warned := lastRunNeed("Beta", []*app.Problem{runProblem("texture-missing", finding.Warning, "log:E9 x4: Could not load Texture2D at 'b'", finding.Likely)}, "", true)
	stale := one
	stale.Counted = false
	n := &Needs{Items: []Need{many, one, warned, stale}}
	if got := LastRunErrors(n); got != 69 {
		t.Fatalf("LastRunErrors = %d, want 69 (68 + 1; warnings and the uncounted stale log add none)", got)
	}
}

// TestRule16LastRunWarningsAreNotNoErrors: a run whose log has ERROR lines RimArcho rates as
// warnings (a failed patch, a missing reference: the game goes on without that content) is
// never "no errors": Can it run's last-run block and Launch's last game line count its
// warnings instead (16 §2.4, §2.3; 1.1.11 VM run V2: 3 failed patches and 9 missing sounds
// read "no errors last time" and "last game · no errors").
func TestRule16LastRunWarningsAreNotNoErrors(t *testing.T) {
	defer SetLang("en")
	SetLang("en")
	var ps []*app.Problem
	for i, def := range []string{"HediffDef[defName=\"Coagulator\"]", "RecipeDef[defName=\"InstallCoagulator\"]", "ThingDef[defName=\"Apparel_CerebrexNode\"]/destroyable"} {
		ps = append(ps, runProblem("patch-failed", finding.Warning, fmt.Sprintf("log:E%d x1: [Integrated Implants] Patch operation Verse.PatchOperationAdd(/Defs/%s) failed [loading x1]", 4+i, def), finding.Certain))
	}
	for i := range 9 {
		ps = append(ps, runProblem("xref-missing", finding.Warning, fmt.Sprintf("log:E%d x1: Could not resolve cross-reference: No Verse.SoundDef named MeleeHit_Sound%d found to give to Verse.Tool fist (using undefined sound instead) [loading x1]", 7+i, i), finding.Likely))
	}
	items := lastRunNeeds("Integrated Implants", ps, "03:56", true)
	n := &Needs{Items: items}
	if LastRunErrors(n) != 0 || LastRunWarnings(n) != 12 {
		t.Fatalf("errors %d, warnings %d; want 0 and 12", LastRunErrors(n), LastRunWarnings(n))
	}
	r := runSummary(items, func(string) string { return "Integrated Implants" })
	if r.Errors != 0 || r.Warnings != 12 {
		t.Fatalf("run summary %+v", r)
	}
	// with errors the block counts the errors as before; the warnings ride along
	ps = append(ps, runProblem("exception", finding.Error, "log:E1 x2: NullReferenceException", finding.Likely))
	r = runSummary(lastRunNeeds("Integrated Implants", ps, "03:56", true), func(string) string { return "Integrated Implants" })
	if r.Errors != 2 || r.Warnings != 12 {
		t.Fatalf("with errors %+v", r)
	}
}

// TestRule16LastRunWarningsMarkAsWarnings: a Mod whose last run logged only lines RimArcho rates
// as warnings (a failed patch, a missing reference) gets the log mark in the warning colour on
// its rows (16 §7: the colour says how bad it is), as its label and every page call them
// warnings; with an error line among them the mark is the error's (VM round W2 2026-12-11:
// "Integrated Implants — 10 warnings" drew the red error tile).
func TestRule16LastRunWarningsMarkAsWarnings(t *testing.T) {
	defer SetLang("en")
	SetLang("en")
	ps := []*app.Problem{runProblem("patch-failed", finding.Warning, "log:E4 x1: [Integrated Implants] Patch operation Verse.PatchOperationAdd(/Defs/HediffDef[defName=\"Coagulator\"]) failed [loading x1]", finding.Certain)}
	mark := func(ps []*app.Problem) (int, Reason) {
		t.Helper()
		items := lastRunNeeds("Integrated Implants", ps, "03:56", true)
		for i := range items {
			items[i].Mods = []string{"ii"}
		}
		n := &Needs{Items: items}
		indexNeeds(n)
		if len(n.Reasons["ii"]) == 0 {
			t.Fatalf("no row reason: %+v", items)
		}
		return n.Status["ii"], n.Reasons["ii"][0]
	}
	if st, r := mark(ps); st != StatusWarn || r.Status != StatusWarn || r.Mark != MarkLog {
		t.Errorf("warnings only: row status %d, reason status %d mark %q; want the log mark as a warning", st, r.Status, r.Mark)
	}
	ps = append(ps, runProblem("exception", finding.Error, "log:E1 x2: NullReferenceException", finding.Likely))
	if st, r := mark(ps); st != StatusLog || r.Status != StatusLog || r.Mark != MarkLog {
		t.Errorf("with an error: row status %d, reason status %d mark %q; want the log mark as an error", st, r.Status, r.Mark)
	}
}

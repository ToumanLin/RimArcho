package view

import (
	"strings"
	"testing"
)

// 16 §2.4: the last-run block says, under each Mod, what most of its errors cost the player
// and shows the most frequent one; a Mod whose errors an item of the list explains links to
// that item.
func TestRunSummarySaysWhatTheErrorsMean(t *testing.T) {
	items := []Need{
		{ID: "dep", Section: SectionBefore, Title: "Alpha needs Lib", Counted: true},
		{ID: "a1", Group: GroupLastRun, Section: SectionRun, Counted: true, Errors: 5, Mods: []string{"a"},
			runKinds: map[string]int{"exception": 4, "texture-missing": 1}, runSample: "NullReferenceException in Alpha.Comp.Tick", runSampleN: 4,
			Related: []Related{{ID: "dep", Text: "related: Alpha needs Lib"}}},
		{ID: "a2", Group: GroupLastRun, Section: SectionRun, Counted: true, Errors: 1, Mods: []string{"a"},
			runKinds: map[string]int{"texture-missing": 1}, runSample: "Could not load Texture2D", runSampleN: 1},
		{ID: "b1", Group: GroupLastRun, Section: SectionRun, Counted: true, Errors: 9, Mods: []string{"b"},
			runKinds: map[string]int{"texture-missing": 9}, runSample: "Could not load Texture2D at 'Things/B'", runSampleN: 9},
	}
	r := runSummary(items, func(id string) string { return strings.ToUpper(id) })
	if r.Errors != 15 || len(r.Mods) != 2 || r.Mods[0].Name != "B" || r.Mods[1].Name != "A" {
		t.Fatalf("summary %+v", r)
	}
	b, a := r.Mods[0], r.Mods[1]
	if b.Kind != "texture-missing" || b.Means != T(logKindMeans["texture-missing"]) || b.Sample != "Could not load Texture2D at 'Things/B'" || b.Cause != nil {
		t.Fatalf("B %+v", b)
	}
	if a.Errors != 6 || a.Kind != "exception" || a.Means != T(logKindMeans["exception"]) || a.Sample != "NullReferenceException in Alpha.Comp.Tick" ||
		a.Cause == nil || a.Cause.ID != "dep" || a.Cause.Text != "Alpha needs Lib" {
		t.Fatalf("A %+v, cause %+v", a, a.Cause)
	}
}

func TestLogSample(t *testing.T) {
	for claim, want := range map[string]string{
		"log:ab12 x45: Could not resolve cross-reference to Verse.ThingDef named Gone [loading x45]": "Could not resolve cross-reference to Verse.ThingDef named Gone",
		"log:ab12 x2: Exception in Tick\n  at Foo.Bar ()":                                            "Exception in Tick",
		"log:ab12 x1: " + strings.Repeat("x", 200) + " [play x1, menu x2]":                           strings.Repeat("x", 119) + "…",
		"log:ab12 x3: [Some Mod] InvalidOperationException: boom":                                    "InvalidOperationException: boom",
		"not a log claim": "",
	} {
		if got := logSample(claim, 120); got != want {
			t.Errorf("%q: %q", claim, got)
		}
	}
}

// 16 §5: the patch items the last run logged fold into one counted item when there are many,
// each Mod's row keeping its own title.
func TestLoggedPatchItemsFold(t *testing.T) {
	var items []Need
	for _, id := range []string{"a", "b", "c", "d"} {
		items = append(items, Need{Title: "a patch of " + id + " for X finds nothing (D)", Mods: []string{id}, Counted: true, Logged: true, Status: StatusWarn, Evidence: &Evidence{}})
	}
	f := foldPatchItems(items)
	if !f.Counted || !f.Logged || f.Dim || f.Status != StatusWarn || f.Title != "4 mods with failed patches in the last run" || len(f.Mods) != 4 ||
		len(f.Parts) != 4 || f.Parts[0] != "a patch of a for X finds nothing (D)" || len(f.Actions) != 2 || f.Actions[1].Kind != ActGameLog {
		t.Fatalf("folded item: %+v", f)
	}
	if r := f.rowReasons["b"]; r.Status != StatusWarn || r.Text != items[1].Title {
		t.Fatalf("row: %+v", r)
	}
}

package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.10: every cluster row names its first attributed Mod for the by-Mod grouping and
// carries the ID its report flag files it under; a wrong-diagnosis report with that ID
// attaches the cluster as the page shows it (kind, count, first line, who it is attributed
// to and the evidence), and a cluster no longer in the log says so.
func TestLogClusterReport(t *testing.T) {
	e, player, _ := realRun(t)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	p, err := view.BuildLogPage(e.App, st, player, nil)
	if err != nil {
		t.Fatal(err)
	}
	var row *view.LogRow
	for i := range p.Rows {
		r := &p.Rows[i]
		if r.Finding != "log:Player.log:"+r.Cluster {
			t.Fatalf("row %s finding %q", r.Cluster, r.Finding)
		}
		if (r.Mod == "") != (r.Mods == "") || (r.Mod != "" && !strings.HasPrefix(r.Mods, r.Mod+" (")) {
			t.Fatalf("row %s mod %q of %q", r.Cluster, r.Mod, r.Mods)
		}
		if row == nil && r.Mod == "Vanilla Expanded Framework" {
			row = r
		}
	}
	if row == nil {
		t.Fatalf("no cluster attributed to Vanilla Expanded Framework in %d rows", len(p.Rows))
	}
	attach := func(finding string) string {
		pr := view.FeedbackProblem{Kind: feedback.KindDiagnosis, Answers: map[string]string{"finding": finding}}
		return view.FeedbackPreview(pr.Text(), view.FeedbackAttachments(e.App, st, pr.Options(), nil))
	}
	text := attach(row.Finding)
	for _, want := range []string{"the diagnosis " + row.Finding, "id: " + row.Finding, "kind: " + row.Code, "attributed to: Vanilla Expanded Framework  oskarpotocki.vanillafactionsexpanded.core"} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q:\n%s", want, text)
		}
	}
	if gone := attach("log:Player.log:E9999"); !strings.Contains(gone, "not in the game log now") {
		t.Errorf("a missing cluster:\n%s", gone)
	}
	if gone := attach("log:Other.log:E1"); !strings.Contains(gone, "not in the game log now") {
		t.Errorf("another file:\n%s", gone)
	}
}

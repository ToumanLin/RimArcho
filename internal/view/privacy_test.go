package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Settings › accounts and network › privacy (16 §2.14 "Privacy"): the remaining switches, the long text
// folded, "Not chosen" the switch's own state, then the ID row with its actions as links.
func TestPrivacyGroup(t *testing.T) {
	e := testkit.New(t)
	g := view.PrivacyGroup(e.App)
	var keys []string
	for _, it := range g.Items {
		keys = append(keys, it.Key)
		if strings.Contains(it.Note, "\n") || len([]rune(it.Note)) > 100 {
			t.Errorf("%s: the note is more than one short line: %q", it.Key, it.Note)
		}
	}
	if strings.Join(keys, " ") != "facts.share network.research network.beta feedback.replies feedback.timings usage.id" {
		t.Fatal(keys)
	}
	f, id := g.Items[0], g.Items[5]
	if g.Items[1].Value != "off" || f.Value != "" || f.ValueNote != "Not chosen" || !strings.Contains(f.Details.Text, "180") {
		t.Fatalf("%+v", f)
	}
	if strings.Join(g.Summary, "|") != "Mod facts not chosen" {
		t.Fatal(g.Summary)
	}
	if !id.Quiet || id.Hover != e.App.UsageID() || !strings.Contains(id.Value, "…") || len(id.Actions) != 3 || id.Actions[1].Confirm == "" {
		t.Fatalf("%+v", id)
	}
	e.MustRun("config", "set", "facts.share", "off")
	if g := view.PrivacyGroup(e.App); g.Items[0].Value != "off" || g.Items[0].ValueNote != "" || strings.Join(g.Summary, "|") != "Mod facts off" {
		t.Fatalf("%+v", g)
	}
}

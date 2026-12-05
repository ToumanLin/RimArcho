package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Settings › accounts and network › privacy (16 §2.14 "Privacy"): the four switches on one line each, the long text
// folded, "not chosen" the switch's own state, then the ID row with its actions as links.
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
	if strings.Join(keys, " ") != "usage.ping facts.share feedback.replies feedback.timings usage.id" {
		t.Fatal(keys)
	}
	u, f, id := g.Items[0], g.Items[1], g.Items[4]
	if u.Value != "" || u.ValueNote != "not chosen" || f.Value != "" || u.Details == nil || !strings.Contains(u.Details.Text, `"kind": "ping"`) || !strings.Contains(f.Details.Text, "180") {
		t.Fatalf("%+v %+v", u, f)
	}
	if strings.Join(g.Summary, "|") != "usage count not chosen|Mod facts not chosen" {
		t.Fatal(g.Summary)
	}
	if !id.Quiet || id.Hover != e.App.UsageID() || !strings.Contains(id.Value, "…") || len(id.Actions) != 3 || id.Actions[1].Confirm == "" {
		t.Fatalf("%+v", id)
	}
	e.MustRun("config", "set", "usage.ping", "on")
	e.MustRun("config", "set", "facts.share", "off")
	if g := view.PrivacyGroup(e.App); g.Items[0].Value != "on" || g.Items[0].ValueNote != "" || strings.Join(g.Summary, "|") != "usage count on|Mod facts off" {
		t.Fatalf("%+v", g)
	}
}

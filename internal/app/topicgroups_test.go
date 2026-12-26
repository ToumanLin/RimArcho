package app_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/autotag"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func tagEnv(t *testing.T, tags string, names ...string) *testkit.Env {
	t.Helper()
	e := groupEnv(t, names...)
	var b strings.Builder
	for i, tg := range strings.Fields(tags) {
		if tg != "-" {
			fmt.Fprintf(&b, "%d:%s\n", 3000000000+i, tg)
		}
	}
	e.WriteFile(filepath.Join(e.Home, "cache", "ember-tags.txt"), b.String())
	e.Open()
	return e
}

func topicName(id string) string { return autotag.Names[id] }

// 07 §2.7: Group by topic puts the ungrouped Mods of a topic at least three share into a
// group named after it, and says why for each; a Mod of a rarer topic or of none stays
// ungrouped, and one the player grouped stays where it is. The preview stores nothing; it is
// applied as shown, in one undo step, and not after the list changed.
func TestRule07TopicGroups(t *testing.T) {
	t.Parallel()
	e := tagEnv(t, "guns farming guns - armor guns guns", "w1", "f1", "w2", "n1", "a1", "w3", "mine")
	newGroup(t, e, "Mine", 0, "mine")
	before := shown(state(t, e))
	p, err := e.App.TopicGroups(topicName)
	if err != nil {
		t.Fatal(err)
	}
	if got := shown(state(t, e)); got != before {
		t.Fatalf("the preview changed the list: %s", got)
	}
	if len(p.Groups) != 1 || !p.Groups[0].New || p.Groups[0].Total != 3 || p.Groups[0].Name != "Weapons & combat" || len(p.Few) != 2 || len(p.None) != 1 {
		t.Fatalf("%+v", p)
	}
	for _, m := range p.Groups[0].Mods {
		if m.Tag != "guns" || m.Why.From != "ember" {
			t.Fatalf("no reason for %+v", m)
		}
	}
	if _, _, err := e.App.ApplyTopicGroups(p.Key, topicName); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "[Weapons & combat: w1 w2 w3] f1 n1 a1 [Mine: mine]")
	if _, m := state(t, e).Groups.Of("t.w1"); !m.Auto {
		t.Fatal("a Mod it placed counts as placed by hand")
	}
	undo(t, e)
	wantShown(t, e, before)
	if _, err := e.App.MoveBlock(modRefs(t, e, "n1"), 2); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.App.ApplyTopicGroups(p.Key, topicName); err != app.ErrTopicChanged {
		t.Fatalf("applied to another list: %v", err)
	}
}

// 07 §2.7: a group of twelve or more gets a sub-group for each narrower topic at least three
// of its Mods share; run again, the Mods it left out or that came since join the groups there
// are. A newly enabled Mod is in no group until then.
func TestRule07TopicSubgroups(t *testing.T) {
	t.Parallel()
	var names, tags []string
	for i := range 14 {
		names = append(names, fmt.Sprintf("w%02d", i))
		tags = append(tags, map[bool]string{true: "guns", false: "weapons"}[i < 4])
	}
	names, tags = append(names, "late", "x"), append(tags, "guns", "-")
	e := tagEnv(t, strings.Join(tags, " "), names...)
	late := modRefs(t, e, "late")
	if _, err := e.App.Disable(late); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.App.ApplyTopicGroups("", topicName); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "[Weapons & combat: [Guns: w00 w01 w02 w03] w04 w05 w06 w07 w08 w09 w10 w11 w12 w13] x")
	if _, err := e.App.Enable(late, app.Placement{}); err != nil {
		t.Fatal(err)
	}
	if x, _ := state(t, e).Groups.Of("t.late"); x != nil {
		t.Fatal("a newly enabled Mod was grouped")
	}
	_, p, err := e.App.ApplyTopicGroups("", topicName)
	if err != nil {
		t.Fatal(err)
	}
	if x, _ := state(t, e).Groups.Of("t.late"); x == nil || x.Name != autotag.Names["guns"] || p.Adds() != 1 || p.Groups[len(p.Groups)-1].New {
		t.Fatalf("%s: %+v", shown(state(t, e)), p.Groups)
	}
}

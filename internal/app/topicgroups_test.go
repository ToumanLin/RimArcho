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
	if _, err := e.App.ApplyTopicPlan(p.Shown()); err != nil {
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
	if _, err := e.App.ApplyTopicPlan(p.Shown()); err != app.ErrTopicChanged {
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
	if _, _, err := e.App.ApplyTopicGroups(topicName); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "[Weapons & combat: [Guns: w00 w01 w02 w03] w04 w05 w06 w07 w08 w09 w10 w11 w12 w13] x")
	if _, err := e.App.Enable(late, app.Placement{}); err != nil {
		t.Fatal(err)
	}
	if x, _ := state(t, e).Groups.Of("t.late"); x != nil {
		t.Fatal("a newly enabled Mod was grouped")
	}
	_, p, err := e.App.ApplyTopicGroups(topicName)
	if err != nil {
		t.Fatal(err)
	}
	if x, _ := state(t, e).Groups.Of("t.late"); x == nil || x.Name != autotag.Names["guns"] || p.Adds() != 1 || p.Groups[len(p.Groups)-1].New {
		t.Fatalf("%s: %+v", shown(state(t, e)), p.Groups)
	}
}

// tagged gives Mods the player's tags, in order.
func tagged(t *testing.T, e *testkit.Env, tags map[string][]string) {
	t.Helper()
	st := state(t, e)
	for n, ts := range tags {
		m := st.Ix.ByID[modRefs(t, e, n)[0]]
		for _, tag := range ts {
			if _, err := e.App.Store.AddTag("", m.LineageID, tag); err != nil {
				t.Fatal(err)
			}
		}
	}
	e.Open()
}

// 07 §2.7: the player's own tags come before the suggested ones. A Mod goes under the first of
// its tags that three or more share there, whatever is suggested for it; only a Mod with no such
// tag goes under its suggestion, and the preview tells the two apart.
func TestRule07TopicOwnTagsFirst(t *testing.T) {
	t.Parallel()
	e := tagEnv(t, "guns guns guns guns guns guns farming", "a", "b", "c", "x", "y", "z", "lone")
	tagged(t, e, map[string][]string{"a": {"Rare", "Vanilla fixes"}, "b": {"Vanilla fixes"}, "c": {"Vanilla fixes", "Rare"}, "x": {"Rare2"}})
	_, p, err := e.App.ApplyTopicGroups(topicName)
	if err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "[Vanilla fixes: a b c] [Weapons & combat: x y z] lone")
	if len(p.Groups) != 2 || !p.Groups[0].Own || p.Groups[0].Mods[0].Tag != "" || p.Groups[1].Own || p.Adds() != 6 {
		t.Fatalf("%+v", p.Groups)
	}
}

// 07 §2.7: run again, it groups anew what it had grouped and the player left alone; a group
// they renamed or locked, or put a Mod in, stays as it is.
func TestRule07TopicAgainAfterTagging(t *testing.T) {
	t.Parallel()
	for _, touch := range []string{"", "rename", "lock", "add"} {
		e := tagEnv(t, "guns guns guns -", "a", "b", "c", "d")
		if _, _, err := e.App.ApplyTopicGroups(topicName); err != nil {
			t.Fatal(err)
		}
		id := state(t, e).Groups[0].ID
		want := "[Weapons & combat: a b c] d"
		var err error
		switch touch {
		case "rename":
			_, err = e.App.RenameGroup(id, "My guns")
			want = "[My guns: a b c] d"
		case "lock":
			_, err = e.App.LockGroup(id, true)
		case "add":
			_, err = e.App.PutInGroup(modRefs(t, e, "d"), id)
			want = "[Weapons & combat: a b c d]"
		default:
			want = "[Mine: a b c] d"
		}
		if err != nil {
			t.Fatal(err)
		}
		if p, err := e.App.TopicGroups(topicName); err != nil || p.Adds() != 0 {
			t.Fatalf("%s: run again with nothing new it moves %d", touch, p.Adds())
		}
		tagged(t, e, map[string][]string{"a": {"Mine"}, "b": {"Mine"}, "c": {"Mine"}})
		if _, _, err := e.App.ApplyTopicGroups(topicName); err != nil {
			t.Fatal(err)
		}
		wantShown(t, e, want)
	}
}

// 07 §2.7: a Mod whose load order keeps it out of its group's block is not put there: it goes
// under its next tag, or stays in none. Here b has to stand after x, x after a, and the
// player's locked group holds x, so a and b cannot be on one side of it.
func TestRule07TopicNoneOutside(t *testing.T) {
	t.Parallel()
	for _, next := range []bool{false, true} {
		e := tagEnv(t, "- - - - - - -", "a", "a2", "a3", "x>a", "b>x", "o1", "o2")
		newGroup(t, e, "Player", 0, "x")
		tags := map[string][]string{"a": {"One"}, "a2": {"One"}, "a3": {"One"}, "b": {"One"}, "o1": {"Two"}, "o2": {"Two"}}
		if next {
			tags["b"] = []string{"One", "Two"}
		}
		tagged(t, e, tags)
		_, p, err := e.App.ApplyTopicGroups(topicName)
		if err != nil {
			t.Fatal(err)
		}
		st := state(t, e)
		pl := st.Place()
		for i := range st.List {
			if pl.Outside(i) {
				t.Errorf("%s: one sits outside its group", shown(st))
			}
		}
		one, _ := st.Groups.Of("t.a2")
		if one == nil || one.Name != "One" || len(one.Mods) != 3 {
			t.Fatalf("%s", shown(st))
		}
		if next != (len(p.Loose) == 0) {
			t.Errorf("next tag %v: %d kept out: %s", next, len(p.Loose), shown(st))
		}
	}
}

// 07 §2.7, §6.1: a Mod with a sub-tag of the player's goes into its parent's group, and into a
// sub-group of the sub-tag when at least three of the group share it.
func TestRule07TopicOwnSubTags(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "r1", "r2", "r3", "w1", "k1", "x")
	tagged(t, e, map[string][]string{"r1": {"Ratkin"}, "r2": {"Ratkin"}, "r3": {"Races", "Ratkin"}, "w1": {"Wolfein"}, "k1": {"Races"}})
	if err := e.App.Store.SetTagParents(map[string]string{"Ratkin": "Races", "Wolfein": "Races"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.App.ApplyTopicGroups(topicName); err != nil {
		t.Fatal(err)
	}
	wantShown(t, e, "[Races: [Ratkin: r1 r2 r3] w1 k1] x")
}

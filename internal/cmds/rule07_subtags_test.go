package cmds_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// subTagHome has four Mods: Ratkin, Wolfein, both under Races; Races alone; and Guns.
func subTagHome(t *testing.T) *testkit.Env {
	e := testkit.New(t)
	for i, id := range []string{"a", "b", "c", "d"} {
		e.AddWorkshop("610"+string(rune('0'+i)), testkit.Sample("tester."+id, "Mod "+strings.ToUpper(id)))
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("tag", "remove", "pkg:ludeon.rimworld", "RimWorld")
	e.MustRun("config", "set", "tags.pinned", ",")
	e.MustRun("tag", "add", "pkg:tester.a", "Ratkin")
	e.MustRun("tag", "add", "pkg:tester.b", "Wolfein")
	e.MustRun("tag", "add", "pkg:tester.c", "Races")
	e.MustRun("tag", "add", "pkg:tester.d", "Guns")
	e.MustRun("tag", "parent", "Ratkin", "wolfein", "--under", "races")
	return e
}

// tree is the tags in order as "tag n", a sub-tag as "parent>tag n".
func tree(t *testing.T, a *app.App) string {
	t.Helper()
	list, err := cmds.TagList(a)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, x := range list {
		s := x.Tag + " " + string(rune('0'+x.N))
		if x.Parent != "" {
			s = x.Parent + ">" + s
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

// 07 §6.1 (GitHub #84): a tag of the player's can stand under one other tag, two levels at
// most. A Mod with the sub-tag counts as having the parent in counts, filters and the filter
// panel, and its own tags stay as they are; a parent no Mod carries is a tag all the same.
func TestRule07SubTags(t *testing.T) {
	t.Parallel()
	e := subTagHome(t)
	if got, want := tree(t, e.App), "Races 3, Races>Ratkin 1, Races>Wolfein 1, Guns 1"; got != want {
		t.Fatalf("tags: %s, want %s", got, want)
	}
	ix, _ := e.App.Index()
	if m, _ := ix.ResolveOne("pkg:tester.a"); !slices.Equal(m.Tags, []string{"Ratkin"}) || !slices.Equal(m.InTags(), []string{"Ratkin", "Races"}) {
		t.Fatalf("a Mod's tags: %v, counts as %v", m.Tags, m.InTags())
	}
	if out := e.MustRun("list", "--filter", "tag:races"); !strings.Contains(out, "Mod A") || !strings.Contains(out, "Mod C") || strings.Contains(out, "Mod D") {
		t.Fatalf("list tag:races:\n%s", out)
	}
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	res, err := lib.Filter(app.LibQuery{Include: []string{"tag:Races"}})
	if err != nil || len(res.Matches) != 3 {
		t.Fatalf("library tag:Races: %d Mods, %v", len(res.Matches), err)
	}
	c := view.TagCandidates(e.App, "main", [][]string{{"Ratkin"}})
	if c[0].Tag != "Ratkin" || c[0].Parent != "Races" || c[1].Tag != "Races" || c[1].Have != 0 {
		t.Fatalf("tag bar: %+v", c)
	}
	for _, bad := range [][]string{
		{"tag", "parent", "Guns", "--under", "Ratkin"}, // Ratkin is a sub-tag
		{"tag", "parent", "Races", "--under", "Guns"},  // Races has sub-tags
		{"tag", "parent", "Guns", "--under", "guns"},
		{"tag", "parent", "nosuch", "--under", "Guns"},
		{"tag", "parent", "Guns"},
	} {
		if out, code := e.Run(bad...); code == 0 {
			t.Fatalf("%v was accepted:\n%s", bad, out)
		}
	}
	e.MustRun("tag", "parent", "Guns", "--under", "Things") // a new name
	if got := tree(t, e.App); !strings.Contains(got, "Things 1, Things>Guns 1") {
		t.Fatalf("a parent no Mod carries: %s", got)
	}
	e.MustRun("tag", "parent", "Guns", "--clear")
	if got := tree(t, e.App); strings.Contains(got, "Things") {
		t.Fatalf("on its own again: %s", got)
	}
}

// 07 §6.1: no edit of a whole tag loses a Mod's tags. A renamed parent keeps its sub-tags, a
// renamed sub-tag its parent; a deleted parent's stand on their own; a merged tag's go under
// what it became, or beside it when that is a sub-tag.
func TestRule07SubTagsFollowEdits(t *testing.T) {
	t.Parallel()
	e := subTagHome(t)
	step := func(want string, args ...string) {
		t.Helper()
		out := e.MustRun(append([]string{"tag"}, args...)...)
		if got := tree(t, e.App); got != want {
			t.Fatalf("%v: %s, want %s\n%s", args, got, want, out)
		}
	}
	step("Kin 3, Kin>Ratkin 1, Kin>Wolfein 1, Guns 1", "rename", "Races", "Kin")
	step("Kin 3, Kin>Rats 1, Kin>Wolfein 1, Guns 1", "rename", "Ratkin", "Rats")
	step("Guns 4, Guns>Rats 1, Guns>Wolfein 1", "merge", "Kin", "--into", "Guns")
	step("Rats 4, Rats>Wolfein 1", "merge", "Guns", "--into", "Rats")
	if out := e.MustRun("tag", "delete", "Rats", "--dry-run"); !strings.Contains(out, "sub-tags: Wolfein: on their own") {
		t.Fatalf("the preview names the sub-tags:\n%s", out)
	}
	step("Wolfein 1", "delete", "Rats")
}

// 07 §6.1, 16 §2.5: the tags' order holds among the tags on their own and among the sub-tags
// of one, kept in tags.pinned; a tag moves with its sub-tags, and not out of its parent.
func TestRule07SubTagOrder(t *testing.T) {
	t.Parallel()
	e := subTagHome(t)
	move := func(want, tag, target string, after bool) {
		t.Helper()
		if err := cmds.MoveTag(e.App, tag, target, after); err != nil {
			t.Fatal(err)
		}
		if got := tree(t, e.App); got != want {
			t.Fatalf("%s to %s: %s, want %s", tag, target, got, want)
		}
	}
	move("Races 3, Races>Wolfein 1, Races>Ratkin 1, Guns 1", "Wolfein", "Ratkin", false)
	move("Guns 1, Races 3, Races>Wolfein 1, Races>Ratkin 1", "Guns", "Races", false)
	move("Guns 1, Races 3, Races>Ratkin 1, Races>Wolfein 1", "Wolfein", "Ratkin", true)
	if err := cmds.MoveTag(e.App, "Ratkin", "Guns", false); err == nil {
		t.Fatal("a sub-tag moved out of its parent")
	}
}

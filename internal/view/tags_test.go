package view_test

import (
	"encoding/json"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Tag candidates (16 §3.8): the selection's own tags first (all, then some), then pinned,
// then by use.
func TestTagCandidatesOwnFirst(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("6100", testkit.Sample("tester.a", "Alpha"))
	e.AddWorkshop("6200", testkit.Sample("tester.b", "Beta"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("tag", "remove", "pkg:ludeon.rimworld", "RimWorld") // the default tag (16 §3.8): not under test here
	e.MustRun("config", "set", "tags.pinned", "framework,visuals")
	e.MustRun("tag", "add", "pkg:tester.a", "popular", "races")
	e.MustRun("tag", "add", "pkg:tester.b", "popular", "weapons")

	got := func(sel ...[]string) []string {
		var out []string
		for _, c := range view.TagCandidates(e.App, "main", sel) {
			out = append(out, c.Tag)
		}
		return out
	}
	want := func(name string, have, exp []string) {
		t.Helper()
		if len(have) != len(exp) {
			t.Fatalf("%s: %v, want %v", name, have, exp)
		}
		for i := range exp {
			if have[i] != exp[i] {
				t.Fatalf("%s: %v, want %v", name, have, exp)
			}
		}
	}
	want("no tags", got([]string{}), []string{"framework", "visuals", "popular", "races", "weapons"})
	want("one mod", got([]string{"weapons", "visuals"}), []string{"visuals", "weapons", "framework", "popular", "races"})
	want("two mods", got([]string{"popular", "races"}, []string{"popular", "weapons"}), []string{"popular", "races", "weapons", "framework", "visuals"})
}

// GitHub #47: with every tag deleted (the pinned ones and the default RimWorld tag too) the
// candidates are an empty list, not null, so the tag bar can make a new one; a new tag, and
// then one named like a deleted tag, are written as on a first tag.
func TestTagCandidatesNoTags(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("6100", testkit.Sample("tester.a", "Alpha"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("tag", "add", "pkg:tester.a", "popular", "races")
	e.MustRun("tag", "note", "races", "humanlikes")
	list, err := cmds.TagList(e.App)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, x := range list {
		all = append(all, x.Tag)
	}
	if _, err := cmds.DeleteTags(e.App, all, false); err != nil {
		t.Fatal(err)
	}
	asJSON := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := asJSON(view.TagCandidates(e.App, "main", [][]string{nil})); got != "[]" {
		t.Fatalf("candidates with no tags: %s, want []", got)
	}
	if list, err = cmds.TagList(e.App); err != nil || asJSON(list) != "[]" {
		t.Fatalf("tag list with no tags: %s %v, want []", asJSON(list), err)
	}
	for _, tag := range []string{"Weapons", "races"} {
		if n, err := e.App.SetTags([]string{"pkg:tester.a"}, []string{tag}, false); err != nil || n != 1 {
			t.Fatalf("add %s: %d %v", tag, n, err)
		}
	}
	list, _ = cmds.TagList(e.App)
	if got := asJSON(list); got != `[{"tag":"races","n":1},{"tag":"Weapons","n":1}]` {
		t.Fatalf("after adding: %s", got) // races comes back without its old note
	}
	c := view.TagCandidates(e.App, "main", [][]string{{"Weapons", "races"}})
	if len(c) != 2 || c[0].Have != 1 || c[1].Have != 1 {
		t.Fatalf("candidates after adding: %+v", c)
	}
}

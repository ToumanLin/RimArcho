package cmds_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §2.6: every group edit is a command, a group is named by its name, Parent/Name or number,
// and `group list` and `list --active` show the groups; a list without any prints as before.
func TestRule07GroupsCommands(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	active := []string{"ludeon.rimworld"}
	for i, n := range []string{"a", "b", "c", "d", "e"} {
		m := testkit.Sample("t."+n, "Mod "+n)
		if n == "d" { // d after e, and e after a: with a and d in one group, e stands between them
			m.LoadAfter = []string{"t.e"}
		} else if n == "e" {
			m.LoadAfter = []string{"t.a"}
		}
		e.AddWorkshop(fmt.Sprint(3000000000+i), m)
		active = append(active, "t."+n)
	}
	e.WriteFile(filepath.Join(e.Home, "cache", "ember-tags.txt"), "3000000001:guns\n3000000002:guns\n3000000004:turrets\n")
	e.WriteModsConfig("1.6.4543 rev1", active...)
	e.Open()
	e.MustRun("scan")
	want := func(out string, parts ...string) {
		t.Helper()
		for _, p := range parts {
			if !strings.Contains(out, p) {
				t.Fatalf("want %q in:\n%s", p, out)
			}
		}
	}
	plain := e.MustRun("list", "--active")
	if strings.Contains(plain, "group") {
		t.Fatalf("a list without groups names groups:\n%s", plain)
	}
	want(e.MustRun("group", "list"), "groups: none", "archo group topics --dry-run")
	want(e.MustRun("group", "new", "First", "pkg:t.a"), "new group 1: First, 1 mod")
	e.MustRun("group", "new", "Inner", "pkg:t.b", "--in", "First")
	want(e.MustRun("group", "list"), "top-level groups: 1, sub-groups: 1 (", "First  [group 1]:", "Mod a", "Inner  [group 2]:", "Mod b")
	want(e.MustRun("list", "--active"), "(group First)", "(group First/Inner)")
	want(e.MustRun("group", "lock", "first/inner"), "First/Inner: order locked")
	want(e.MustRun("group", "put", "2", "pkg:t.b"), "put 1 mod in First/Inner")
	want(e.MustRun("group", "list"), "[group 2, order locked]")
	e.MustRun("group", "unlock", "2")
	e.MustRun("group", "rename", "Inner", "Renamed")
	e.MustRun("group", "out", "pkg:t.b")
	e.MustRun("group", "put", "First", "pkg:t.d")
	e.MustRun("group", "remove", "Renamed")
	e.MustRun("sort")
	// d or a is outside: e has to stand between them
	want(e.MustRun("group", "list"), "outside their group (load order):", "in First; it has to load", "pkg:t.e")
	want(e.MustRun("list", "--active"), "(outside its group First)")
	want(e.MustRun("group", "topics", "--dry-run"), "group by topic: 3 mods, top-level groups: 1, sub-groups: 0", "Weapons & combat  3  suggested tag:", "Guns · ")
	if out := e.MustRun("group", "list"); strings.Contains(out, "Weapons") {
		t.Fatalf("a dry run changed the list:\n%s", out)
	}
	want(e.MustRun("group", "topics"), "grouped 3 mods by topic")
	want(e.MustRun("group", "sort", "Weapons & combat"), "sorted Weapons & combat")
	if out, code := e.Run("group", "lock", "Nope"); code == 0 || !strings.Contains(out, `no group "Nope"`) {
		t.Fatalf("%d %s", code, out)
	}
	if out, code := e.Run("group", "new", " "); code == 0 {
		t.Fatalf("a group with no name:\n%s", out)
	}
	e.MustRun("group", "remove", "First")
	e.MustRun("group", "remove", "Weapons & combat")
	want(e.MustRun("group", "list"), "groups: none")
}

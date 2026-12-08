package cmds_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §3.8: a Mod's tags keep their order; tag order puts the named ones first; a new tag
// goes last.
func TestRule163TagOrderAndNewTagLast(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("6100", testkit.Sample("tester.a", "Alpha"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("tag", "add", "pkg:tester.a", "one", "two")
	if out := e.MustRun("tag", "order", "pkg:tester.a", "two"); !strings.Contains(out, "tags: two, one") {
		t.Fatalf("tag order:\n%s", out)
	}
	e.MustRun("tag", "add", "pkg:tester.a", "three")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	pd, err := e.App.Store.PlayerDataAll(st.Ix.Env.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range pd {
		if strings.Contains(strings.Join(d.Tags, ","), "three") {
			if got := strings.Join(d.Tags, ","); got != "two,one,three" {
				t.Fatalf("tags %q, want two,one,three", got)
			}
			return
		}
	}
	t.Fatal("no Lineage has the new tag")
}

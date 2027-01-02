package app_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule07ClearHistory: 07 §3.1, GitHub #123: clearing a list's history removes its undo
// and redo steps and lists only its newest version. The list and what is unsaved stay, and so
// does a version a game was played with, unlisted, for its Mods' last played dates. Later
// versions are listed again; a new list that gets a removed one's ID starts with a whole history.
func TestRule07ClearHistory(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for i, x := range []string{"a", "b", "c", "d"} {
		e.AddWorkshop(fmt.Sprint(1001+i), testkit.Mod{Name: "Mod " + x, PackageID: "tester." + x})
	}
	e.AddEnv(false)
	e.MustRun("scan")
	save := func(x string) {
		e.MustRun("enable", "pkg:tester."+x)
		e.MustRun("save")
	}
	save("a")
	save("b")
	save("c")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	p, s := st.Plan, e.App.Store
	all, err := s.Versions(p.ID)
	if err != nil || len(all) < 3 {
		t.Fatalf("versions: %d %v", len(all), err)
	}
	newest, played := all[0].N, all[1].N
	if err := s.AddLaunchRecord(&store.LaunchRecord{EnvID: p.EnvID, Started: e.Now(), Method: "direct", PlanID: p.ID, VersionN: played}); err != nil {
		t.Fatal(err)
	}
	e.MustRun("enable", "pkg:tester.d") // unsaved
	before := e.MustRun("list")
	if out := e.MustRun("history", "clear", "--dry-run"); !strings.Contains(out, "nothing changed") || s.VersionCount(p.ID) != len(all) {
		t.Fatalf("dry run: %s", out)
	}
	e.MustRun("history", "clear")
	numbers := func(vs []*store.Version, err error) (out []int) {
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range vs {
			out = append(out, v.N)
		}
		return out
	}
	if got := fmt.Sprint(numbers(s.Versions(p.ID))); got != fmt.Sprint([]int{newest}) {
		t.Errorf("listed after the clear: %s, want v%d", got, newest)
	}
	if got := fmt.Sprint(numbers(s.AllVersions(p.ID))); got != fmt.Sprint([]int{newest, played}) {
		t.Errorf("kept: %s, want v%d and the played v%d", got, newest, played)
	}
	if n := s.StepCount(p.ID, "undo") + s.StepCount(p.ID, "redo"); n != 0 {
		t.Errorf("%d steps left", n)
	}
	if got := e.MustRun("list"); got != before {
		t.Errorf("the list changed:\n%s\nwas\n%s", got, before)
	}
	e.MustRun("save")
	if got := fmt.Sprint(numbers(s.Versions(p.ID))); got != fmt.Sprint([]int{newest + 1, newest}) {
		t.Errorf("after the next save: %s", got)
	}
	if out := e.MustRun("history", "clear"); !strings.Contains(out, "1 version") {
		t.Errorf("second clear: %s", out)
	}

	if err := s.DeletePlan(p.ID); err != nil {
		t.Fatal(err)
	}
	if s.Meta(store.HistoryKey(p.ID)) != "" {
		t.Error("a new list would inherit the clear")
	}
}

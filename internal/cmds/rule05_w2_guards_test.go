package cmds_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/corpus"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 05 §4.5: `problems --all` folds the info rows into one row per code only above 30 of them
// (TestProblemsAllFoldsInfo checks the folding with a lower limit).
func TestRule05InfoFoldsAbove30(t *testing.T) {
	if *cmds.InfoFoldLimit != 30 {
		t.Errorf("info rows fold above %d, want 30", *cmds.InfoFoldLimit)
	}
}

// 05 §4.6: status names the corpus in use as "W47, 1.7; <source>, N logs", or "none for 1.7
// (…)" when no bundle has the game version, and says when newer data needs a newer RimArcho.
func TestRule05CorpusLine(t *testing.T) {
	t.Parallel()
	for ch, want := range map[*corpus.Choice]string{
		{Game: "1.7"}: "none for 1.7 (no corpus bundle has this game version yet)",
		{Game: "1.7", Data: "2026-W47", Origin: corpus.Workshop, Logs: 812}:                  "W47, 1.7; Workshop Archo Monitor, 812 logs",
		{Game: "1.6", Data: "2026-W40", Origin: corpus.Embedded, Logs: 3, NewerFormat: true}: "W40, 1.6; built in, 3 logs; newer corpus data needs a newer RimArcho",
	} {
		if got := cmds.CorpusLine(*ch); got != want {
			t.Errorf("CorpusLine(%+v) = %q, want %q", *ch, got, want)
		}
	}
}

// 05 §5.3: harmony --mod for a Mod outside the current list answers from stored facts and
// names at most three of the lists that hold it.
func TestRule05HarmonyOutsideNamesThreeLists(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	e.MustRun("analyze")
	for i := range 4 {
		e.MustRun("plan", "new", fmt.Sprint("List ", i), "--from", "current")
	}
	e.MustRun("disable", ref(e, "Mod C"))
	out := e.MustRun("harmony", "--mod", ref(e, "Mod C"))
	if !strings.Contains(out, "from an earlier analysis of this copy") || strings.Count(out, "plan:List ") != 3 {
		t.Errorf("lists named, want three:\n%s", out)
	}
}

package app_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 03 §4.2: when the game folder moves and a Mod is deleted at the same time, the source is
// rebound first (the Instances keep their IDs) and the unmatched items then become identity
// questions.
func TestRule03RebindFirstThenQuestions(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	for i := 0; i < 5; i++ {
		e.WriteMod(filepath.Join(e.Game, "Mods", fmt.Sprintf("Local%d", i)), testkit.Sample(fmt.Sprintf("tester.l%d", i), fmt.Sprintf("Local %d", i)))
	}
	scanNow(t, e)
	ids := map[string]string{}
	for _, m := range allMods(t, e) {
		ids[m.Name] = m.ID
	}
	newGame := filepath.Join(e.Root, "OtherDrive", "Games", "RimWorld")
	e.Move(e.Game, newGame)
	e.Remove(filepath.Join(newGame, "Mods", "Local4"))
	e.WriteMod(filepath.Join(newGame, "Mods", "Local4 renamed"), testkit.Sample("tester.renamed4", "Local 4"))
	if out := e.MustRun("env", "set", "main", "--game", newGame); strings.Count(out, "  rebound  ") != 2 {
		t.Fatalf("want official and local rebound:\n%s", out)
	}
	sid := scanNow(t, e)
	for i := 0; i < 4; i++ {
		n := fmt.Sprintf("Local %d", i)
		if m := one(t, e, n); m.ID != ids[n] || m.Status != identity.Live {
			t.Fatalf("%s: %s %s, want %s live", n, m.ID, m.Status, ids[n])
		}
	}
	wantKinds(t, eventsOf(t, e, sid), map[string]int{identity.EvDisappeared: 1, identity.EvDiscovered: 1})
	qs, _ := e.App.Store.Questions(mustEnv(t, e), false)
	if len(qs) != 1 || qs[0].CandidateID != ids["Local 4"] {
		t.Fatalf("questions %+v, want one about Local 4", qs)
	}
}

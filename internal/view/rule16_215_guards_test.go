package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.15 "found": adding checks every name first (valid, not repeated in the batch, not an
// existing Game Config); a clash adds none of the games and says which name to change.
func TestRule16215AddingGamesChecksEveryNameFirst(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	other := e.OtherGame("other", "1.5.4409 rev1118")
	game := func(name, folder string) view.GameFound {
		return view.GameFound{Name: name, Game: folder, Version: "1.5.4409 rev1118", Saves: "shared"}
	}
	rule16215Envs := func() int {
		es, err := e.App.Store.Envs()
		if err != nil {
			t.Fatal(err)
		}
		return len(es)
	}
	before := rule16215Envs()
	for _, tc := range []struct {
		batch []view.GameFound
		names string
	}{
		{[]view.GameFound{game("fresh", other), game("fresh", e.Game)}, "fresh"},
		{[]view.GameFound{game("fresh", other), game("main", e.Game)}, "main"},
		{[]view.GameFound{game("fresh", other), game("", e.Game)}, ""},
	} {
		added, err := view.CreateGames(e.App, tc.batch)
		if err == nil || len(added) != 0 {
			t.Errorf("batch %+v: added %v, err %v", tc.batch, added, err)
			continue
		}
		if tc.names != "" && !strings.Contains(err.Error(), tc.names) {
			t.Errorf("the refusal does not name %q: %v", tc.names, err)
		}
		if got := rule16215Envs(); got != before {
			t.Fatalf("a refused batch added games: %d configs, want %d", got, before)
		}
	}
}

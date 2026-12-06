package gui

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// A pack with no sidebar row (built for a game version another Game Config has) keeps its
// name as its page's title: the breadcrumb is "packs / <name>", not empty (1.1.9 VM round:
// the page opened from a stale row lost its title after the launch).
func TestPackWithoutRowHasItsTitle(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	other := e.OtherGame("OtherGame", "1.5.4409 rev1118")
	e.MustRun("env", "add", "second", "--game", other, "--saves", "own")
	e.MustRun("env", "use", "main")
	b, err := json.Marshal(app.Pack{Format: 2, Name: "old", Game: "1.5.4409 rev1118", Entries: []app.PackEntry{{PackageID: "ludeon.rimworld", Name: "Core", Official: true}}})
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(e.App.PacksDir(), "old", "pack.json"), string(b))
	sh := api.Shell()
	for _, g := range sh.Nav {
		for _, it := range g.Items {
			for _, k := range it.Kids {
				if k.ID == "pack:old" {
					t.Fatal("another game's pack has a sidebar row")
				}
			}
		}
	}
	got := sh.Crumbs["pack:old"]
	if len(got) == 0 || got[len(got)-1].Label != "old" || got[len(got)-2].ID != "packs" {
		t.Fatalf("crumbs %+v", got)
	}
}

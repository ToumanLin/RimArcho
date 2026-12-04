package view_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Add Game Config's "the game's current list" (16 §2.15): the found game says how many Mods
// its ModsConfig.xml enables, and a config with its own saves folder starts from a copy of
// that file instead of the copied config's list.
func TestAddGameConfigStartsFromTheGamesList(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	var found *view.GameFound
	for _, g := range view.FindGames(e.App) {
		if g.Current {
			found = &g
		}
	}
	if found == nil || found.GameMods == 0 {
		t.Fatalf("the current game's ModsConfig.xml count: %+v", found)
	}
	one := *found
	one.Name, one.AddConfig, one.Saves, one.Like, one.GameList = "own-copy", true, app.SavesOwn, "main", true
	if _, err := view.CreateGames(e.App, []view.GameFound{one}); err != nil {
		t.Fatal(err)
	}
	ne, _ := e.App.Store.EnvByName("own-copy")
	if ne == nil {
		t.Fatal("no config added")
	}
	want, _ := os.ReadFile(env.ModsConfigPath(e.UserData))
	got, err := os.ReadFile(env.ModsConfigPath(ne.UserDataRoot))
	if err != nil || string(got) != string(want) {
		t.Fatalf("the game's ModsConfig.xml was not copied: %v", err)
	}
	if p, _ := e.App.Store.CurrentPlan(ne.ID); p != nil {
		t.Fatalf("the copied config's list was taken: %s", p.Name)
	}
}

// The Launch page's game-update line (16 §2.3): a new Version.txt since the scan, or a
// Steam manifest that flags an update; none otherwise.
func TestGameUpdateLine(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	ge, _ := e.App.Store.EnvByName("main")
	if l := view.GameUpdateHome(e.App, ge); l != nil {
		t.Fatalf("no update yet: %+v", l)
	}
	manifest := filepath.Join(filepath.Dir(filepath.Dir(e.Game)), "appmanifest_294100.acf")
	e.WriteFile(manifest, "\"AppState\"\n{\n\t\"appid\"\t\"294100\"\n\t\"StateFlags\"\t\"6\"\n\t\"buildid\"\t\"1\"\n}\n")
	if l := view.GameUpdateHome(e.App, ge); l == nil || l.Text != "Steam has an update waiting" || l.Link != "back up main first" {
		t.Fatalf("Steam update: %+v", l)
	}
	e.WriteFile(manifest, "\"AppState\"\n{\n\t\"StateFlags\"\t\"4\"\n\t\"buildid\"\t\"1\"\n}\n")
	if l := view.GameUpdateHome(e.App, ge); l != nil {
		t.Fatalf("installed and current: %+v", l)
	}
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.6.9999 rev1")
	if l := view.GameUpdateHome(e.App, ge); l == nil || l.Text != "updated to 1.6.9999 rev1 since the last scan" {
		t.Fatalf("version changed: %+v", l)
	}
}

// VM 2026-12-03 V2 bug 5: adding a config with "the game's current list" and its own saves
// replaced the list open in the window (not the current one) with the game's list. The new
// data folder has no write record; its copied ModsConfig.xml is the new config's own first
// list, never an outside change of the list the session has open (07 §1.4, §4.3).
func TestAddGameConfigLeavesTheOpenListAlone(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("plan", "new", "other")
	other, _ := e.App.Store.PlanByName("other")
	if other == nil {
		t.Fatal("no list other")
	}
	if _, err := e.App.OpenPlanID(other.ID); err != nil {
		t.Fatal(err)
	}
	before, _ := e.App.Store.LatestVersion(other.ID)
	st, err := e.App.Loadout()
	if err != nil || st.Plan.ID != other.ID {
		t.Fatalf("the open list: %v %+v", err, st)
	}
	entries := st.WS.Entries
	var found *view.GameFound
	for _, g := range view.FindGames(e.App) {
		if g.Current {
			found = &g
		}
	}
	one := *found
	one.Name, one.AddConfig, one.Saves, one.Like, one.GameList = "own-copy", true, app.SavesOwn, "main", true
	if _, err := view.CreateGames(e.App, []view.GameFound{one}); err != nil {
		t.Fatal(err)
	}
	ne, _ := e.App.Store.EnvByName("own-copy")
	// The window reads the new config (a switch, a background read) with the list still open.
	e.App.EnvName = "own-copy"
	if _, err := e.App.Loadout(); err != nil {
		t.Fatal(err)
	}
	e.App.EnvName = "main"
	if _, err := e.App.Loadout(); err != nil {
		t.Fatal(err)
	}
	after, _ := e.App.Store.LatestVersion(other.ID)
	if after.N != before.N {
		t.Fatalf("the open list got a version: v%d → v%d (%s)", before.N, after.N, after.Note)
	}
	if ws, _ := e.App.Store.Workspace(other.ID); ws == nil || ws.Entries != entries {
		t.Fatalf("the open list changed")
	}
	p, _ := e.App.Store.CurrentPlan(ne.ID)
	if p == nil || p.ID == other.ID {
		t.Fatalf("the new config's first list: %+v", p)
	}
	if v, _ := e.App.Store.LatestVersion(p.ID); v == nil || v.Source != "import" {
		t.Fatalf("the new config's list is not the game's: %+v", v)
	}
}

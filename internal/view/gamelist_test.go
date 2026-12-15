package view_test

import (
	"os"
	"path/filepath"
	"strings"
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
	// the card of a used game names every config that uses it (pre-release VM round 2026-12-15)
	for _, g := range view.FindGames(e.App) {
		if g.Current && strings.Join(g.Configs, ",") != "main,own-copy" {
			t.Fatalf("configs of the used game: %q", g.Configs)
		}
	}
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
	if l := view.GameUpdateHome(e.App, ge); l == nil || l.Text != "Steam update waiting" || l.Link != "Back up main first" {
		t.Fatalf("Steam update: %+v", l)
	}
	e.WriteFile(manifest, "\"AppState\"\n{\n\t\"StateFlags\"\t\"4\"\n\t\"buildid\"\t\"1\"\n}\n")
	if l := view.GameUpdateHome(e.App, ge); l != nil {
		t.Fatalf("installed and current: %+v", l)
	}
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.6.9999 rev1")
	if l := view.GameUpdateHome(e.App, ge); l == nil || l.Text != "Updated to 1.6.9999 rev1 since the last scan" {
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

// 07 §4.3 (review of the V2 bug 5 fix, writerPlan): a Game Config whose current list was
// imported has no write record. A real outside edit of its ModsConfig.xml, read while the
// session has another list open, goes to the Game Config's current list, never the open one.
func TestOutsideEditWithoutRecordGoesToTheCurrentList(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	e.WriteMod(filepath.Join(e.Workshop, "4242"), testkit.Sample("test.outside", "Outside"))
	e.MustRun("scan")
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
	e.App.EnvName = "own-copy"
	if _, err := e.App.Loadout(); err != nil { // first use: the game's list is imported
		t.Fatal(err)
	}
	cur, _ := e.App.Store.CurrentPlan(ne.ID)
	if v, _ := e.App.Store.LatestVersion(cur.ID); v == nil || v.Source != "import" {
		t.Fatalf("own-copy's current list is not imported: %+v", v)
	}
	if mcs, _ := e.App.Store.ModsConfigStateAt(ne.UserDataRoot); mcs != nil && mcs.WriterPlan != 0 {
		t.Fatalf("an imported list has a write record: %+v", mcs)
	}
	e.MustRun("plan", "new", "other")
	other, _ := e.App.Store.PlanByName("other")
	if _, err := e.App.OpenPlanID(other.ID); err != nil {
		t.Fatal(err)
	}
	otherWS, _ := e.App.Store.Workspace(other.ID)
	// The player enables a Mod in the game (an outside edit of own-copy's file).
	e.ModsConfig = filepath.Join(ne.UserDataRoot, "Config", "ModsConfig.xml")
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "test.outside")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if st.Plan.ID != other.ID {
		t.Fatalf("the open list is no longer open: %+v", st.Plan)
	}
	if ws, _ := e.App.Store.Workspace(other.ID); ws.Entries != otherWS.Entries {
		t.Fatal("the outside edit went to the open list")
	}
	if ws, _ := e.App.Store.Workspace(cur.ID); !strings.Contains(ws.Entries, "test.outside") {
		t.Fatalf("own-copy's current list missed the outside edit: %s", ws.Entries)
	}
}

// Review of the V2 bug 5 fix: --plan is resolved before a Game Config's first use imports
// its ModsConfig.xml, so a mistyped name is refused and creates no list. (The registry's
// deploy set already resolves it first; syncLocked checks it too, so a change there keeps
// this.)
func TestFirstUseResolvesPlanFirst(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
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
	plans, _ := e.App.Store.Plans()
	e.App.EnvName, e.App.PlanName = "own-copy", "no-such-list"
	if _, err := e.App.Loadout(); err == nil {
		t.Fatal("a mistyped --plan was accepted")
	}
	if id := e.App.Store.CurrentPlanID(ne.ID); id != 0 {
		t.Fatalf("a mistyped --plan imported a list: %d", id)
	}
	if after, _ := e.App.Store.Plans(); len(after) != len(plans) {
		t.Fatalf("a mistyped --plan created a list: %d → %d", len(plans), len(after))
	}
}

// The first-run guide's games (16 §2.15, #62): a folder with the game's data but none of
// its programs is found but marked NoProgram (the guide leaves it unticked and says why), and
// comes after a game that can start.
func TestFindGamesMarksFolderWithoutProgram(t *testing.T) {
	e := testkit.New(t)
	stray := filepath.Join(e.Root, "Games", "RimWorld")
	e.CopyTemplate("core", filepath.Join(stray, "Data", "Core"))
	e.App.Detect.ManualRoots = []string{stray}
	gs := view.FindGames(e.App)
	if len(gs) != 2 || gs[0].Game != e.Game || gs[0].NoProgram || gs[1].Game != stray || !gs[1].NoProgram {
		t.Fatalf("found %+v", gs)
	}
}

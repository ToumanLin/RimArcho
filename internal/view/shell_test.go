package view_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// shellEnv: Alpha is enabled and needs Harmony, which is installed but not enabled: one
// "breaks the game" item.
func shellEnv(t *testing.T) (*testkit.Env, *view.Board, *view.Needs) {
	view.SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("2009463077", testkit.Mod{PackageID: "brrainz.harmony", Name: "Harmony"})
	a := testkit.Sample("tester.a", "Alpha")
	a.Deps = []string{"brrainz.harmony"}
	e.AddWorkshop("1001", a)
	e.WriteMod(filepath.Join(e.Game, "Mods", "B"), testkit.Sample("tester.b", "Beta"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.a")
	e.AddEnv(false)
	e.MustRun("scan")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	return e, b, checkedNeeds(t, e.App, b.St, ps)
}

func TestNavAndPath(t *testing.T) {
	t.Parallel()
	e, _, n := shellEnv(t)
	plans, err := view.PlanRows(e.App)
	if err != nil || len(plans) != 1 {
		t.Fatalf("plans %+v %v", plans, err)
	}
	g := view.Nav(n.Count, plans, []view.PackRow{{Name: "Main"}})
	if len(g) != 3 || g[0].Title != "Playing" || g[1].Title != "Library" || g[2].Title != "Saves" {
		t.Fatalf("three groups, Playing, Library and Saves (16 §2.1): %+v", g)
	}
	var ids, keys []string
	for _, gr := range g {
		for _, it := range gr.Items {
			ids, keys = append(ids, it.ID), append(keys, it.Key)
		}
	}
	if strings.Join(ids, ",") != "home,needs,log,plan,packs,library,env,import,saves,review" {
		t.Fatalf("order %v", ids)
	}
	// Saves and Import have no shift key: shift+1–8 stay the eight entries the TUI also has (16 §3.5)
	if strings.Join(keys, ",") != "shift+1,shift+2,shift+3,shift+4,shift+5,shift+6,shift+8,,," {
		t.Fatalf("keys %v", keys)
	}
	// Texture optimisation is Mod library's last sub-entry and keeps shift+7 (16 §2.1)
	lib := g[1].Items[2]
	if tx := lib.Kids[len(lib.Kids)-1]; lib.ID != view.PageLibrary || tx.ID != view.PageTextures || tx.Key != "shift+7" {
		t.Fatalf("textures under Mod library: %+v", lib.Kids)
	}
	if g[0].Items[1].Badge != n.Count || n.Count == 0 {
		t.Fatalf("badge %d, needs %d", g[0].Items[1].Badge, n.Count)
	}
	// only Can it run carries a number (16 §2.1)
	for _, gr := range g {
		for _, it := range gr.Items {
			if it.ID != view.PageNeeds && it.Badge != 0 {
				t.Fatalf("%s has a number: %+v", it.ID, it)
			}
		}
	}
	path := func(id string) string {
		var out []string
		for _, c := range view.NavPath(g, id) {
			out = append(out, c.Label+"="+c.ID)
		}
		return strings.Join(out, " / ")
	}
	for id, want := range map[string]string{
		"env":          "Library=plan / Game config=env / Overview=env",
		"mod-settings": "Library=plan / Game config=env / Mod options=mod-settings",
		"plan":         "Library=plan / Lists=plan",
		plans[0].Page:  "Library=plan / Lists=plan / default=" + plans[0].Page,
		"plans":        "Library=plan / Lists=plan / All lists=plans",
		"needs":        "Playing=home / Diagnostics=needs / Checks=needs",
		"performance":  "Playing=home / Diagnostics=needs / Performance reports=performance",
		"log":          "Playing=home / Game log=log",
		"saves":        "Saves=saves / All saves=saves",
		"review":       "Saves=saves / Play review=review",
		"changes":      "Library=plan / Mod library=library / Updates & Changes=changes",
		"library":      "Library=plan / Mod library=library / All mods=library",
		"textures":     "Library=plan / Mod library=library / Texture optimisation=textures",
		"pack:Main":    "Library=plan / Packs=packs / Main=pack:Main",
		"settings":     "Settings=settings",
		"nowhere":      "",
	} {
		if got := path(id); got != want {
			t.Errorf("NavPath(%s) = %q, want %q", id, got, want)
		}
	}
}

func TestBuildHome(t *testing.T) {
	t.Parallel()
	e, b, n := shellEnv(t)
	if view.BreakCount(n) != 1 {
		t.Fatalf("break count %d: %+v", view.BreakCount(n), n.Items)
	}
	t0 := e.Now()
	packs := []view.PackRow{
		{Name: "Old", Facts: "f", Played: "played", PlayedAt: t0.Add(-48 * time.Hour)},
		{Name: "Zed", Played: "Never played"},
		{Name: "Amber", Played: "Never played"},
	}
	// The list was launched yesterday (a pack launch later does not count for it).
	e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: b.St.Ix.Env.ID, Started: t0.Add(-24 * time.Hour), Method: "steam", Command: "x", PlanID: e.App.Store.CurrentPlanID(b.St.Ix.Env.ID)})
	e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: b.St.Ix.Env.ID, Started: t0.Add(-time.Hour), Method: "pack:Old", Command: "x"})
	plans, _ := view.PlanRows(e.App)
	h := view.BuildHome(e.App, b, n, plans, packs)
	var order []string
	for _, r := range h.Rows {
		order = append(order, r.Name)
		if r.GameVersion != "1.6.4633 rev1261" {
			t.Fatalf("full game version on plan and pack rows: %+v", r)
		}
	}
	if strings.Join(order, ",") != "default,Old,Amber,Zed" {
		t.Fatalf("order %v", order)
	}
	plan := h.Rows[0]
	if plan.Kind != view.RowPlan || plan.Env != "main  1.6" || !strings.HasPrefix(plan.Played, "Played ") {
		t.Fatalf("plan row %+v", plan)
	}
	// the meta line: how many mods, and how they change (16 §2.3)
	if !strings.HasSuffix(plan.Facts, " mods") && !strings.Contains(plan.Facts, " mods  ") || plan.Mode != "Follows Workshop updates" {
		t.Fatalf("plan meta %q / %q", plan.Facts, plan.Mode)
	}
	// Never analysed: the state says so instead of a count that may be short.
	if n.Never && (plan.State != "Not checked yet" || plan.Level != "") {
		t.Fatalf("plan state %+v", plan)
	}
	n.Never = false
	h = view.BuildHome(e.App, b, n, plans, packs)
	if r := h.Rows[0]; r.State != "1 problem in this list" || r.Level != view.LevelBad {
		t.Fatalf("plan state %+v", r)
	}
	if r := h.Rows[2]; r.State != "Checked when created" || r.Level != view.HomeOK {
		t.Fatalf("pack state %+v", r)
	}
	if r := h.Rows[1]; r.Mode != "Versions locked · own saves" || r.Facts != "f" {
		t.Fatalf("pack meta %+v", r)
	}
	packs[0].Mods = 42
	h = view.BuildHome(e.App, b, n, plans, packs)
	if r := h.Rows[1]; r.Facts != "42 mods" {
		t.Fatalf("pack facts %+v", r)
	}
	if h.Changes == nil || h.Changes.Text != "nothing changed" {
		t.Fatalf("the plan's changes: %+v", h.Changes)
	}
	game := e.OtherGame("other", "1.7.4985 rev1269")
	e.MustRun("env", "add", "other", "--game", game)
	other, err := e.App.Store.EnvByName("other")
	if err != nil || other == nil {
		t.Fatalf("other Game Config: %v", err)
	}
	op, err := e.App.Store.CreatePlan(other.ID, "Other list", e.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := e.App.Store.SetCurrentPlan(other.ID, op.ID); err != nil {
		t.Fatal(err)
	}
	view.AddOtherEnvs(e.App, h, b.St.Ix.Env.ID)
	found := false
	for _, r := range h.Rows {
		if r.OtherEnv {
			found = true
			if r.GameVersion != "1.7.4985 rev1269" || r.Env != "other  1.7" {
				t.Fatalf("other Game Config version: %+v", r)
			}
			// each Game Config's rows say which list is its current one, so picking that
			// game on Launch keeps its list (16 §2.3; VM round 2A 2026-11-23)
			if r.Kind == view.RowPlan && r.Current != (r.Plan == op.ID) {
				t.Fatalf("other Game Config's current list: %+v", r)
			}
		}
	}
	if !found {
		t.Fatal("missing other Game Config rows")
	}
}

func TestFindAndAddGames(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	gs := view.FindGames(e.App)
	if len(gs) != 1 || gs[0].Name != "1.6" || gs[0].Launch != "steam" || gs[0].Workshop == "" || gs[0].Env != "" || gs[0].Version == "" {
		t.Fatalf("found %+v", gs)
	}
	names, err := view.AddGames(e.App, gs)
	if err != nil || strings.Join(names, ",") != "1.6" {
		t.Fatalf("added %v, %v", names, err)
	}
	if cur, err := e.App.Env(); err != nil || cur.Name != "1.6" {
		t.Fatalf("current %v %v", cur, err)
	}
	// Found again: it is in use (with a free name for another Game Config), and adding it
	// again without AddConfig does nothing.
	gs = view.FindGames(e.App)
	if len(gs) != 1 || gs[0].Env != "1.6" || gs[0].Name != "1.6-2" {
		t.Fatalf("again %+v", gs)
	}
	if names, err := view.AddGames(e.App, gs); err != nil || len(names) != 0 {
		t.Fatalf("again: %v %v", names, err)
	}
	g, err := view.GameAt(e.App, `"`+e.Game+`"`)
	if err != nil || g.Env != "1.6" || g.Launch != "steam" {
		t.Fatalf("typed %+v %v", g, err)
	}
	// macOS: picking RimWorld.app itself names the game folder around it
	e.WriteFile(filepath.Join(e.Game, "RimWorld.app", "Contents", "Info.plist"), "")
	if g, err := view.GameAt(e.App, filepath.Join(e.Game, "RimWorld.app")); err != nil || g.Game != e.Game {
		t.Errorf("RimWorld.app: %+v %v, want the folder %s", g, err, e.Game)
	}
	if _, err := view.GameAt(e.App, e.Root); err == nil {
		t.Fatal("not a game folder was accepted")
	}
	// Add Game Config (16 §2.15): another config of the used game, with its own saves
	// folder, the settings of 1.6 and a new Core and DLC list.
	one := gs[0]
	one.AddConfig, one.Saves, one.Like, one.NewList = true, "own", "1.6", true
	names, err = view.CreateGames(e.App, []view.GameFound{one})
	if err != nil || strings.Join(names, ",") != "1.6-2" {
		t.Fatalf("add config: %v %v", names, err)
	}
	added, err := e.App.Store.EnvByName("1.6-2")
	if err != nil || added == nil || added.GameRoot != e.Game || !strings.HasPrefix(added.UserDataRoot, e.Home) {
		t.Fatalf("added config %+v %v", added, err)
	}
	// A custom saves folder needs its path.
	one.Name, one.Saves = "1.6-3", "custom"
	if _, err := view.CreateGames(e.App, []view.GameFound{one}); err == nil {
		t.Fatal("custom saves without a folder was accepted")
	}
}

// Two typed folders of one version, added in one pass: the suggested names differ (the
// page passes the names it already shows), and a clashing batch adds none of its games.
func TestAddTwoGamesOfOneVersion(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	if _, err := view.AddGames(e.App, view.FindGames(e.App)); err != nil {
		t.Fatal(err)
	}
	g2, err := view.GameAt(e.App, e.OtherGame("game2", "1.6.4871 rev1"))
	if err != nil || g2.Name != "1.6-2" {
		t.Fatalf("first typed game %+v %v", g2, err)
	}
	g3, err := view.GameAt(e.App, e.OtherGame("game3", "1.6.4871 rev1"), "1.6", g2.Name)
	if err != nil || g3.Name != "1.6-3" {
		t.Fatalf("second typed game %+v %v", g3, err)
	}
	envCount := func() int {
		envs, err := e.App.Store.Envs()
		if err != nil {
			t.Fatal(err)
		}
		return len(envs)
	}
	for _, names := range [][2]string{{"1.6-2", "1.6-2"}, {"1.6-2", "1.6"}, {"1.6-2", "bad name"}} {
		a, b := *g2, *g3
		a.Name, b.Name = names[0], names[1]
		if out, err := view.CreateGames(e.App, []view.GameFound{a, b}); err == nil || len(out) != 0 {
			t.Fatalf("%v: added %v, %v", names, out, err)
		}
		if n := envCount(); n != 1 {
			t.Fatalf("%v: a refused batch left %d Game Configs", names, n)
		}
	}
	out, err := view.CreateGames(e.App, []view.GameFound{*g2, *g3})
	if err != nil || strings.Join(out, ",") != "1.6-2,1.6-3" || envCount() != 3 {
		t.Fatalf("added %v, %v", out, err)
	}
}

// The home page's large card is what is applied: a pack applied on the home page while the
// same plan is current, else the current plan; another environment's rows never are.
func TestPickFeatured(t *testing.T) {
	t.Parallel()
	h := &view.Home{Rows: []view.HomeRow{
		{Kind: view.RowPlan, Name: "Main", Current: true, EnvName: "main"},
		{Kind: view.RowPack, Name: "Old", EnvName: "main"},
		{Kind: view.RowPack, Name: "Old", EnvName: "test", OtherEnv: true},
	}}
	view.PickFeatured(h, "", "main", 7)
	if h.Featured != 0 {
		t.Fatalf("no setting: %d", h.Featured)
	}
	view.PickFeatured(h, view.FeaturedValue("main", "Old", 7), "main", 7)
	if h.Featured != 1 {
		t.Fatalf("applied pack: %d", h.Featured)
	}
	// the current plan changed since: the pack is no longer what is applied
	view.PickFeatured(h, view.FeaturedValue("main", "Old", 7), "main", 8)
	if h.Featured != 0 {
		t.Fatalf("lapsed: %d", h.Featured)
	}
}

// TestRule16UnfinishedGame: manual selection cannot register an unfinished
// download or reserve its folder against a retry (16 §2.15).
func TestRule16UnfinishedGame(t *testing.T) {
	e := testkit.New(t)
	marker := filepath.Join(e.Game, ".rimarcho", "game-294100")
	e.WriteFile(marker, "1:2")
	if _, err := view.GameAt(e.App, e.Game); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatal(err)
	}
	if _, err := e.App.CheckDownloadDir(e.Game); err != nil {
		t.Fatal(err)
	}
	e.WriteFile(marker+".ready", "1:2")
	if _, err := view.GameAt(e.App, e.Game); err != nil {
		t.Fatal(err)
	}
}

func TestGameAtOwnSavesDoesNotTakeDefaultPair(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.MustRun("env", "add", "own", "--game", e.Game, "--saves", "own")
	g, err := view.GameAt(e.App, e.Game)
	if err != nil {
		t.Fatal(err)
	}
	if g.Env != "" || g.Name == "" {
		t.Fatalf("default pair unavailable: %+v", g)
	}
	e.MustRun("env", "add", "default", "--game", e.Game, "--user-data", g.UserData)
	g, err = view.GameAt(e.App, e.Game)
	if err != nil || g.Env != "default" {
		t.Fatalf("default pair not recognized: %+v %v", g, err)
	}
}

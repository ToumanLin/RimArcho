package view_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func TestPhase3EnvironmentViews(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("env", "add", "sibling", "--like", "main")
	other := e.OtherGame("second", "1.6.4633 rev1261")
	e.MustRun("env", "add", "another", "--game", other, "--saves", "own")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	page := view.BuildEnvPage(e.App, st)
	if len(page.Envs) != 3 || page.Envs[0].Name != "another" || page.Envs[1].Name != "main" || page.Envs[2].Name != "sibling" {
		t.Fatalf("group order: %+v", page.Envs)
	}
	if page.Envs[1].List != st.Plan.Name || page.Envs[2].List != st.Plan.Name {
		t.Fatalf("shared list not shown for both configs: %+v", page.Envs)
	}
	if page.Envs[1].GameID != page.Envs[2].GameID || page.Envs[1].Installation != page.Envs[2].Installation || !page.Envs[1].Current {
		t.Fatalf("groups/current: %+v", page.Envs)
	}
	if len(page.Groups) != 1 || page.Groups[0].Title != "This game config" || len(page.Groups[0].Items) != 7 {
		t.Fatalf("settings: %+v", page.Groups)
	}
	preview, err := e.App.EnvRemovePreview("main")
	if err != nil {
		t.Fatal(err)
	}
	if preview.LastSibling || !strings.Contains(strings.Join(view.EnvRemovalLines(preview), " "), "mod library and analysis stay") {
		t.Fatalf("sibling preview: %+v", preview)
	}
	last, err := e.App.EnvRemovePreview("another")
	if err != nil {
		t.Fatal(err)
	}
	if !last.LastSibling || !strings.Contains(strings.Join(view.EnvRemovalLines(last), " "), "last game config") {
		t.Fatalf("last preview: %+v", last)
	}
	// while the siblings' game is there, another folder is a game of main's own (03 §6.2)
	split, err := e.App.EnvGameChangePreview("main", e.Root+"/relocated")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(strings.Join(split, " ")), "only game config main") {
		t.Fatal(split)
	}
	// the game folder moved: its Game Configs follow
	relocated := filepath.Join(e.Root, "relocated")
	if err := os.Rename(e.Game, relocated); err != nil {
		t.Fatal(err)
	}
	move, err := e.App.EnvGameChangePreview("main", relocated)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(relocated, e.Game); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(strings.Join(move, " ")), "1 other game configs use this folder and will change too: sibling") {
		t.Fatal(move)
	}
	reattach, err := e.App.EnvGameChangePreview("main", other)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(strings.Join(reattach, " ")), "only game config main") {
		t.Fatal(reattach)
	}
	data, _ := json.MarshalIndent(page, "", "  ")
	t.Log(strings.ReplaceAll(string(data), e.Root, "<fixture>"))
	t.Log(view.EnvRemovalLines(preview))
	t.Log(view.EnvRemovalLines(last))
	t.Log(move)
	t.Log(reattach)
}

func TestLegacyAliasNoticeAndProtonOwnSaves(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	other := e.OtherGame("old-alias", "1.6.4633 rev1261")
	e.MustRun("env", "add", "legacy", "--game", other, "--saves", "own")
	legacy, _ := e.App.Store.EnvByName("legacy")
	// Pre-upgrade root keys remain distinct even when paths later resolve to the same installation.
	if _, err := e.App.Store.DB.Exec("UPDATE game SET game_root=? WHERE id=?", e.Game, legacy.GameID); err != nil {
		t.Fatal(err)
	}
	page := view.BuildEnvPage(e.App, nil)
	if len(page.Notices) != 1 || !strings.Contains(page.Notices[0], "legacy, main") {
		t.Fatalf("notices: %+v", page.Notices)
	}
	// building (drawing) the page is not reading the notice; acknowledging it is
	if again := view.BuildEnvPage(e.App, nil); len(again.Notices) != 1 {
		t.Fatal("alias notice gone before it was acknowledged")
	}
	if err := e.App.AcknowledgeAliasNotice(); err != nil {
		t.Fatal(err)
	}
	if again := view.BuildEnvPage(e.App, nil); len(again.Notices) != 0 {
		t.Fatal("alias notice repeated")
	}
	es, _ := e.App.Store.Envs()
	if len(es) != 2 || es[0].GameID == es[1].GameID {
		t.Fatal("alias notice merged records")
	}
	if err := os.MkdirAll(filepath.Join(e.Steam, "steamapps", "compatdata", "294100", "pfx"), 0755); err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(e.Game, "RimWorldWin64.exe"), "synthetic")
	e.App.Detect.GOOS = "linux"
	// Add Game Config no longer refuses an own saves folder for a Proton game (09 §2: the folder
	// reaches Wine as a Z: path); this home's two legacy installations still ask for --like.
	own := []view.GameFound{{Name: "proton-own", Game: e.Game, Env: "main", AddConfig: true, Saves: app.SavesOwn}}
	if _, err := view.CreateGames(e.App, own); err != nil && strings.Contains(err.Error(), "Proton games") {
		t.Fatalf("Proton own saves refused: %v", err)
	}
}

func TestGameAndConfigTextAreDistinct(t *testing.T) {
	defer view.SetLang("auto")
	for _, lang := range []struct{ code, game, config string }{{"en", "Game", "Game Config"}, {"zh", "\u6e38\u620f", "\u6e38\u620f\u914d\u7f6e"}, {"ja", "\u30b2\u30fc\u30e0", "\u30b2\u30fc\u30e0\u69cb\u6210"}} {
		view.SetLang(lang.code)
		if got := view.T("Game"); got != lang.game {
			t.Errorf("%s generic game label = %q", lang.code, got)
		}
		if got := view.T("Game Config"); got != lang.config {
			t.Errorf("%s config label = %q", lang.code, got)
		}
	}
}

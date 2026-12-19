package gui

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §4.1, 11 §2.4: the details' vote buttons get the vote or why there is none; after Steam
// was out of reach, reads stay quiet instead of starting a worker per Mod, and a cast tries.
func TestWorkshopVoteGUI(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "fake DLL")
	var calls atomic.Int32
	nl := string(rune(10))
	answer := func(args []string) string { return "VOTE " + args[1] + " ok up\nDONE " + args[0] + " 1" }
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		calls.Add(1)
		return answer(args), nil
	}
	contract := func(st *WorkshopVoteState, err error, want string) {
		t.Helper()
		b, _ := json.Marshal(st)
		if err != nil || string(b) != want {
			t.Fatalf("%s %v, want %s", b, err, want)
		}
	}
	st, err := api.WorkshopVote("8100")
	contract(st, err, `{"vote":"up","state":"ok"}`)
	st, err = api.CastWorkshopVote("8100", "down")
	contract(st, err, `{"vote":"up","state":"ok"}`) // the fake keeps its answer; the call went out
	if _, err := api.CastWorkshopVote("8100", "sideways"); err == nil {
		t.Fatal("a vote that is neither up nor down")
	}
	if _, err := api.WorkshopVote("not-a-number"); err == nil {
		t.Fatal("not a Workshop ID")
	}

	// Steam refuses: failed, with Steam's reason, and reads go on
	answer = func(args []string) string { return "VOTE " + args[1] + " failed:15 none\nDONE " + args[0] + " 1" }
	st, err = api.CastWorkshopVote("8100", "up")
	if err != nil || st.State != "failed" || !strings.Contains(st.Text, "own RimWorld") {
		t.Fatalf("refused: %+v %v", st, err)
	}
	// signed out, then the quiet period: no worker for the next read, a cast still tries
	answer = func([]string) string { return steamworks.ErrorLine(steamworks.NotSignedIn) }
	st, err = api.WorkshopVote("8200")
	contract(st, err, `{"vote":"","state":"signed-out","text":"Sign in to Steam to vote"}`)
	before := calls.Load()
	st, err = api.WorkshopVote("8300")
	contract(st, err, `{"vote":"","state":"signed-out","text":"Sign in to Steam to vote"}`)
	if calls.Load() != before {
		t.Fatal("a read in the quiet period started the worker")
	}
	answer = func([]string) string {
		return steamworks.ErrorLine("Steam API did not start; is Steam running and signed in?")
	}
	st, err = api.CastWorkshopVote("8300", "up")
	contract(st, err, `{"vote":"","state":"steam","text":"Start Steam to vote (with an account that owns RimWorld)"}`)
	if calls.Load() != before+1 {
		t.Fatal("a cast did not try Steam")
	}
	answer = func([]string) string { return steamworks.ErrorLine(steamworks.Offline) }
	st, err = api.CastWorkshopVote("8300", "up")
	contract(st, err, `{"vote":"","state":"offline","text":"Steam is offline. Go online to vote"}`)
	// the worker gave no answer: the vote may have gone through; no quiet period after it
	answer = func([]string) string { return "" }
	st, err = api.CastWorkshopVote("8300", "up")
	contract(st, err, `{"vote":"","state":"unsure","text":"Steam did not answer in time. The vote may have gone through: check again shortly"}`)
	before = calls.Load()
	answer = func(args []string) string { return "VOTE " + args[1] + " ok up" + nl + "DONE " + args[0] + " 1" }
	st, err = api.WorkshopVote("8300")
	contract(st, err, `{"vote":"up","state":"ok"}`)
	if calls.Load() != before+1 {
		t.Fatal("a read after an unfinished call stayed quiet")
	}
	// no steam_api64.dll in the game folder
	answer = func([]string) string {
		return steamworks.ErrorLine("no " + steamworks.LibName + " in the runtime folder")
	}
	st, err = api.WorkshopVote("8500")
	contract(st, err, `{"vote":"","state":"no-dll","text":"The game folder has no `+steamworks.LibName+`. Verify the game's files in Steam"}`)
	// the game's steam_api64.dll is a Steam emulator (11 §2): never loaded, the thumbs dimmed
	// quietly, and reads stay away from it
	answer = func([]string) string {
		return steamworks.ErrorLine("the game's " + steamworks.LibName + " " + steamworks.NotValve + " (not signed): a Steam emulator or a changed file; Workshop actions need Valve's")
	}
	st, err = api.CastWorkshopVote("8500", "up")
	contract(st, err, `{"vote":"","state":"not-valve","text":"The game's `+steamworks.LibName+` is not Valve's. Votes need Steam's own"}`)
	before = calls.Load()
	st, err = api.WorkshopVote("8600")
	contract(st, err, `{"vote":"","state":"not-valve","text":"The game's `+steamworks.LibName+` is not Valve's. Votes need Steam's own"}`)
	if calls.Load() != before {
		t.Fatal("a read after a refused library started the worker")
	}
	// Steam is back: a cast clears the quiet period
	answer = func(args []string) string { return "VOTE " + args[1] + " ok up\nDONE " + args[0] + " 1" }
	st, err = api.CastWorkshopVote("8300", "up")
	contract(st, err, `{"vote":"up","state":"ok"}`)
	st, err = api.WorkshopVote("8400")
	contract(st, err, `{"vote":"up","state":"ok"}`)
}

// VM V3 2026-12-14: after Steam was out of reach, reads in the quiet period answer from what
// the window holds; the reason is in the language of now, not the one of the read that found
// Steam closed (the thumbs kept Traditional Chinese after a switch to English).
func TestWorkshopVoteQuietTextFollowsLanguage(t *testing.T) {
	lang := view.Lang()
	t.Cleanup(func() { view.SetLang(lang) })
	view.SetLang("zh")
	e, api, _ := fixture(t)
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "fake DLL")
	e.App.SteamWorker = func(string, []string) (string, error) {
		return steamworks.ErrorLine(steamworks.NotSignedIn), nil
	}
	st, err := api.WorkshopVote("8200")
	if err != nil || st.State != "signed-out" || st.Text != view.T("Sign in to Steam to vote") || st.Text == "Sign in to Steam to vote" {
		t.Fatalf("zh: %+v %v", st, err)
	}
	view.SetLang("en")
	st, err = api.WorkshopVote("8300") // the quiet period: no worker
	if err != nil || st.State != "signed-out" || st.Text != "Sign in to Steam to vote" {
		t.Fatalf("after the switch: %+v %v", st, err)
	}
}

// TestRule16SteamFavoritesGUI: favorites are read fresh for the signed-in
// player. Only explicit writes invoke a change and require a receipt (16 §4.1).
func TestRule16SteamFavoritesGUI(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "fake DLL")
	calls := []string{}
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		switch args[0] {
		case steamworks.Favorites:
			if len(calls) > 1 {
				return "DONE favorites 0", nil
			}
			return `FAVORITE {"id":"421","title":"Example"}
DONE favorites 1`, nil
		case steamworks.FavoriteRemove:
			return "ITEM 421 ok 0\nDONE favorite-remove 1", nil
		case steamworks.FavoriteAdd:
			return "ITEM 421 failed:15 0\nDONE favorite-add 1", nil
		}
		t.Fatal(args)
		return "", nil
	}
	rows, err := api.WorkshopFavorites()
	if err != nil || len(rows) != 1 || rows[0].ID != "421" {
		t.Fatal(rows, err)
	}
	if _, err = api.SetWorkshopFavorite("ws:421", false); err == nil {
		t.Fatal("bad id")
	}
	if id, err := api.SetWorkshopFavorite("421", false); err != nil || id != "421" {
		t.Fatal(id, err)
	}
	if _, err = api.SetWorkshopFavorite("421", true); err == nil {
		t.Fatal("unconfirmed write")
	}
	if rows, err = api.WorkshopFavorites(); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	if strings.Join(calls, "|") != "favorites|favorite-remove 421|favorite-add 421|favorites" {
		t.Fatal(calls)
	}
}

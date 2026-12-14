package app_test

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// fakeVoter keeps votes like Steam: vote reads them, vote-up / vote-down cast them.
func fakeVoter(votes map[uint64]string, calls *[]string) func(dir string, args []string) (string, error) {
	return func(_ string, args []string) (string, error) {
		*calls = append(*calls, strings.Join(args, " "))
		var out []string
		for _, s := range args[1:] {
			id, _ := strconv.ParseUint(s, 10, 64)
			switch args[0] {
			case steamworks.VoteUp:
				votes[id] = steamworks.Up
			case steamworks.VoteDown:
				votes[id] = steamworks.Down
			}
			v := votes[id]
			if v == "" {
				v = steamworks.None
			}
			out = append(out, steamworks.VoteLine(steamworks.ItemVote{ID: id, Result: "ok", Vote: v}))
		}
		out = append(out, steamworks.DoneLine(args[0], len(args)-1))
		return strings.Join(out, "\n"), nil
	}
}

// 11 §2.4: a vote is read and cast through the Steam worker, for a Workshop item only;
// without Steam, or without a signed-in user, it is SteamUnavailable with the page.
func TestWorkshopVote(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.AddWorkshop("7100", testkit.Sample("tester.vote", "Vote Me"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Plain"), testkit.Sample("tester.plain", "Plain"))
	scanNow(t, e)
	steamDLL(e)
	votes := map[uint64]string{}
	var calls []string
	e.App.SteamWorker = fakeVoter(votes, &calls)
	ref := refID(t, e, "Vote Me", source.Workshop)

	v, err := e.App.WorkshopVote(ref, "")
	if err != nil || v.Vote != steamworks.None || v.WorkshopID != "7100" || v.Name != "Vote Me" {
		t.Fatalf("read: %+v %v", v, err)
	}
	if v, err = e.App.WorkshopVote(ref, "up"); err != nil || v.Vote != steamworks.Up {
		t.Fatalf("up: %+v %v", v, err)
	}
	if v, err = e.App.WorkshopVote("ws:7100", "down"); err != nil || v.Vote != steamworks.Down {
		t.Fatalf("down by ws: %+v %v", v, err)
	}
	// an item that is not installed is named by its Workshop ID
	if v, err = e.App.WorkshopVote("ws:9900", ""); err != nil || v.WorkshopID != "9900" || v.ID != "" {
		t.Fatalf("not installed: %+v %v", v, err)
	}
	want := []string{"vote 7100", "vote-up 7100", "vote-down 7100", "vote 9900"}
	if strings.Join(calls, "|") != strings.Join(want, "|") {
		t.Fatalf("worker calls %q", calls)
	}
	if _, err := e.App.WorkshopVote(ref, "sideways"); err == nil {
		t.Fatal("a vote that is neither up nor down")
	}
	if _, err := e.App.WorkshopVote(refID(t, e, "Plain", source.Local), "up"); err == nil || !strings.Contains(err.Error(), "not a Workshop item") {
		t.Fatalf("local Mod: %v", err)
	}
	if len(calls) != len(want) {
		t.Fatalf("refusals reached Steam: %q", calls)
	}

	// Steam without a signed-in user, then not running: unavailable, with the page
	var u *app.SteamUnavailable
	e.App.SteamWorker = func(string, []string) (string, error) {
		return steamworks.ErrorLine(steamworks.NotSignedIn), errors.New("exit status 3")
	}
	if _, err := e.App.WorkshopVote(ref, "up"); !errors.As(err, &u) || u.Why != steamworks.NotSignedIn || len(u.URLs) != 1 || !strings.HasSuffix(u.URLs[0], "?id=7100") {
		t.Fatalf("not signed in: %v", err)
	}
	// Steam refuses the call: its result in words, not unavailable
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		return steamworks.VoteLine(steamworks.ItemVote{ID: 7100, Result: "failed:15", Vote: steamworks.None}) + "\n" + steamworks.DoneLine(args[0], 1), nil
	}
	_, err = e.App.WorkshopVote(ref, "up")
	if !errors.Is(err, app.ErrVoteRefused) || errors.Is(err, app.ErrSteamUnavailable) || !strings.Contains(err.Error(), "own RimWorld") {
		t.Fatalf("refused: %v", err)
	}
}

// 13 §1.3: each cast writes a workshop.vote row (ok, failed, refused); reads write none.
func TestWorkshopVoteLog(t *testing.T) {
	nl := string(rune(10))
	t.Parallel()
	e := setup(t, false)
	e.AddWorkshop("7100", testkit.Sample("tester.vote", "Vote Me"))
	scanNow(t, e)
	steamDLL(e)
	var calls []string
	e.App.SteamWorker = fakeVoter(map[uint64]string{}, &calls)
	ref := refID(t, e, "Vote Me", source.Workshop)
	e.App.WorkshopVote(ref, "")
	e.App.WorkshopVote(ref, "up")
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		return steamworks.VoteLine(steamworks.ItemVote{ID: 7100, Result: "failed:2", Vote: steamworks.None}) + nl + steamworks.DoneLine(args[0], 1), nil
	}
	e.App.WorkshopVote(ref, "down")
	e.App.SteamWorker = func(string, []string) (string, error) { return steamworks.ErrorLine(steamworks.Offline), nil }
	e.App.WorkshopVote("ws:9900", "up")
	e.App.SteamWorker = func(string, []string) (string, error) { return "", errors.New("killed") }
	e.App.WorkshopVote(ref, "up")
	rows, err := e.App.Operations(oplog.Query{Op: oplog.Vote})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		got = append(got, r.Subject+"|"+r.Target+"|"+r.Result+"|"+r.Detail)
	}
	want := []string{
		"Vote Me|workshop:7100|ok|up",
		"Vote Me|workshop:7100|failed|down; Steam did not take the vote: Steam refused the vote",
		"Workshop 9900|workshop:9900|refused|up; Steam is offline",
		"Vote Me|workshop:7100|failed|up; Steam is not available (the Steam call did not finish: killed)",
	}
	if strings.Join(got, nl) != strings.Join(want, nl) {
		t.Fatalf("rows: %s", strings.Join(got, nl))
	}
}

// 11 §2.4: why Steam was out of reach, for the vote buttons.
func TestSteamUnavailableKind(t *testing.T) {
	for why, want := range map[string]string{
		steamworks.NotSignedIn: "signed-out", steamworks.Offline: "offline",
		"the Steam call did not finish: signal: killed":                                  "unfinished",
		"the game install has no " + steamworks.LibName:                                  "no-dll",
		"the game's " + steamworks.LibName + " " + steamworks.NotValve + " (not signed)": "not-valve",
		"Steam API did not start; is Steam running and signed in?":                       "not-running",
	} {
		if got := (&app.SteamUnavailable{Why: why}).Kind(); got != want {
			t.Errorf("%s: %s", why, got)
		}
	}
}

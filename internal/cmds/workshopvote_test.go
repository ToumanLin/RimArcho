package cmds_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func voteEnv(t *testing.T) (*testkit.Env, *[]string) {
	e := testkit.New(t)
	e.AddWorkshop("8100", testkit.Sample("tester.vote", "Vote Me"))
	e.AddEnv(false)
	e.MustRun("scan")
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "fake")
	var calls []string
	vote := "none"
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		switch args[0] {
		case "vote-up":
			vote = "up"
		case "vote-down":
			vote = "down"
		}
		return "VOTE 8100 ok " + vote + "\nDONE " + args[0] + " 1\n", nil
	}
	return e, &calls
}

// 13 §4.2, 11 §2.4: archo workshop vote shows and casts the player's vote; MCP never does.
func TestWorkshopVoteCommand(t *testing.T) {
	t.Parallel()
	e, calls := voteEnv(t)
	if out := e.MustRun("workshop", "vote", "ws:8100"); !strings.Contains(out, "your vote: not voted") || !strings.Contains(out, "Vote Me  ws:8100") || !strings.Contains(out, "archo workshop vote ws:8100 up") {
		t.Fatalf("read: %s", out)
	}
	if out := e.MustRun("workshop", "vote", "ws:8100", "down"); !strings.HasPrefix(out, "voted down") {
		t.Fatalf("down: %s", out)
	}
	if out, code := e.Run("workshop", "vote", "ws:8100", "maybe"); code != cmds.ExitUsage || !strings.Contains(out, "up or down") {
		t.Fatalf("bad vote: %d %s", code, out)
	}
	out, code := cmds.ExecuteContext(cmds.ForMCP(context.Background()), e.App, []string{"workshop", "vote", "ws:8100", "up"})
	if code != cmds.ExitError || !strings.Contains(out, "only the player votes") {
		t.Fatalf("MCP: %d %s", code, out)
	}
	if strings.Join(*calls, "|") != "vote 8100|vote-down 8100" {
		t.Fatalf("worker calls %q", *calls)
	}
}

// archo typed in a process Archo started (origin agent) is refused; the command panel of a
// window Archo started is the player's and votes.
func TestWorkshopVoteRefusesArcho(t *testing.T) {
	e, calls := voteEnv(t)
	t.Setenv(oplog.EnvVar, oplog.Agent)
	if out, code := cmds.ExecuteContext(cmds.FromShell(context.Background()), e.App, []string{"workshop", "vote", "ws:8100", "up"}); code != cmds.ExitError || len(*calls) != 0 {
		t.Fatalf("agent shell: %d %s %q", code, out, *calls)
	}
	if out, code := e.Run("workshop", "vote", "ws:8100", "up"); code != cmds.ExitOK || !strings.HasPrefix(out, "voted up") {
		t.Fatalf("command panel: %d %s", code, out)
	}
}

// TestRule11WorkshopFavorite: only a player can request a Steam favorite change;
// success requires confirmation for the requested item (11 §2.4, 13 §1.2).
func TestRule11WorkshopFavorite(t *testing.T) {
	e, _ := voteEnv(t)
	var calls []string
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		return "ITEM 8100 ok 0\nDONE " + args[0] + " 1\n", nil
	}
	argv := []string{"workshop", "favorite", "ws:8100", "add"}
	if _, code := cmds.ExecuteContext(cmds.ForMCP(context.Background()), e.App, argv); code == 0 {
		t.Fatal("MCP changed favorites")
	}
	t.Setenv(oplog.EnvVar, oplog.Agent)
	if _, code := cmds.ExecuteContext(cmds.FromShell(context.Background()), e.App, argv); code == 0 {
		t.Fatal("agent changed favorites")
	}
	if _, code := e.Run("workshop", "favorite", "ws:8100", "toggle"); code != cmds.ExitUsage {
		t.Fatal(code)
	}
	e.MustRun(argv...)
	e.MustRun("workshop", "favorite", "ws:8100", "remove")
	if _, code := e.Run("workshop", "favorite", "ws:9999", "remove"); code == 0 {
		t.Fatal("wrong item accepted")
	}
	if got := strings.Join(calls, "|"); got != "favorite-add 8100|favorite-remove 8100|favorite-remove 9999" {
		t.Fatal(got)
	}
	rows, err := e.App.Operations(oplog.Query{Op: oplog.Favorite})
	if err != nil || len(rows) != 3 {
		t.Fatal(rows, err)
	}
}

// TestRule11FavoritesList: fresh player-only reads reject incomplete results
// and never issue a vote, download or subscription (11 §2.4).
func TestRule11FavoritesList(t *testing.T) {
	e, _ := voteEnv(t)
	calls := 0
	data := `FAVORITE {"id":"123","title":"Example"}
DONE favorites 1`
	e.App.SteamWorker = func(_ string, args []string) (string, error) {
		if strings.Join(args, " ") != "favorites" {
			t.Fatal(args)
		}
		calls++
		return data, nil
	}
	argv := []string{"workshop", "favorites"}
	if _, code := cmds.ExecuteContext(cmds.ForMCP(context.Background()), e.App, argv); code == 0 || calls != 0 {
		t.Fatal("agent read favorites")
	}
	if out := e.MustRun(argv...); !strings.Contains(out, "Example") || !strings.Contains(out, "ws:123") {
		t.Fatal(out)
	}
	data = "DONE favorites 0"
	if out := e.MustRun(argv...); !strings.Contains(out, "favorites: 0") {
		t.Fatal(out)
	}
	data = "DONE favorites 1"
	if _, code := e.Run(argv...); code == 0 || calls != 3 {
		t.Fatal("accepted incomplete response")
	}
}

// TestRule11ConnectorAccountGuard: agent shells and MCP never prompt the
// player to sign in or change Workshop collections (11 §1, 13 §1.2).
func TestRule11ConnectorAccountGuard(t *testing.T) {
	e, _ := voteEnv(t)
	t.Setenv(oplog.EnvVar, oplog.Agent)
	for _, argv := range [][]string{{"workshop", "forget-login"}, {"workshop", "account-download", "42"}, {"workshop", "collection", "create", "New", "42"}, {"workshop", "collection", "remove", "18", "42"}} {
		for _, ctx := range []context.Context{cmds.ForMCP(context.Background()), cmds.FromShell(context.Background())} {
			if out, code := cmds.ExecuteContext(ctx, e.App, argv); code == 0 || !strings.Contains(out, "only the player") {
				t.Fatal(argv, out, code)
			}
		}
	}
}

// TestRule11ForgetWorkshopLogin: the player can forget only the Connector
// login offline, even when the helper is missing (11 §1).
func TestRule11ForgetWorkshopLogin(t *testing.T) {
	e := testkit.New(t)
	path := filepath.Join(e.App.AccountsDir(), "rsc-login-v1.dpapi")
	e.WriteFile(path, "synthetic")
	e.WriteFile(path+".other", "untouched")
	for range 2 {
		e.MustRun("workshop", "forget-login")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("login not removed")
	}
	if _, err := os.Stat(path + ".other"); err != nil {
		t.Fatal(err)
	}
}

package cmds_test

import (
	"context"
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

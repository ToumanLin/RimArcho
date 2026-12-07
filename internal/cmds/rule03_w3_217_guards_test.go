package cmds_test

// Wave-3 guards (w3-03-217-full) for 03 rows whose guard was judged by reading
// (docs/prune/rules/03.tsv).

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 03 §3.3: env list prints a player-log line for each Game Config.
func TestRule03EnvListPrintsPlayerLog(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(true)
	e.MustRun("env", "add", "own", "--like", "main", "--saves", "own")
	envs, err := e.App.Store.Envs()
	if err != nil || len(envs) != 2 {
		t.Fatalf("Game Configs: %d %v", len(envs), err)
	}
	for _, x := range envs {
		e.WriteFile(filepath.Join(x.UserDataRoot, "Player.log"), "synthetic log")
	}
	out := e.MustRun("env", "list")
	if n := strings.Count(out, "player-log:"); n != 2 {
		t.Fatalf("player-log lines = %d, want 2:\n%s", n, out)
	}
}

// 03 §3.2: env detect only suggests: with no game found it prints the locations it tried,
// and it writes no Game Config.
func TestRule03EnvDetectNothingFoundListsTried(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	nowhere := filepath.Join(e.Root, "nowhere", "RimWorld")
	e.App.Detect.SteamRoots = []string{}
	e.App.Detect.ManualRoots = []string{nowhere}
	out := e.MustRun("env", "detect")
	if !strings.Contains(out, "game: not found") || !strings.Contains(out, "tried") || !strings.Contains(out, nowhere) {
		t.Fatalf("env detect with nothing found:\n%s", out)
	}
	if envs, err := e.App.Store.Envs(); err != nil || len(envs) != 0 {
		t.Fatalf("env detect wrote Game Configs: %d %v", len(envs), err)
	}
}

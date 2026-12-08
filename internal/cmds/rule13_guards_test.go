package cmds_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func rule13Env(t *testing.T) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	return e
}

// 13 §4.2 "Exchange": `loadout export --out` never overwrites an existing file; the error
// says so and the file keeps its bytes.
func TestRule13ExportOutNeverOverwrites(t *testing.T) {
	t.Parallel()
	e := rule13Env(t)
	out := filepath.Join(t.TempDir(), "list.txt")
	if err := os.WriteFile(out, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	text, code := e.Run("loadout", "export", "--out", out)
	if code != cmds.ExitError || !strings.Contains(text, "nothing is overwritten") {
		t.Errorf("export over an existing file: exit %d\n%s", code, text)
	}
	if b, _ := os.ReadFile(out); string(b) != "mine" {
		t.Errorf("the existing file was changed: %q", b)
	}
	fresh := filepath.Join(filepath.Dir(out), "new.txt")
	if _, code := e.Run("loadout", "export", "--out", fresh); code != cmds.ExitOK {
		t.Fatalf("export to a new file: exit %d", code)
	}
	if b, err := os.ReadFile(fresh); err != nil || len(b) == 0 {
		t.Errorf("export to a new file wrote nothing (%v)", err)
	}
}

// 13 §4.2 `log`: --since cannot be combined with --cluster or --text; either is a usage error
// (exit 2).
func TestRule13LogSinceNotWithClusterOrText(t *testing.T) {
	t.Parallel()
	e := rule13Env(t)
	for _, argv := range [][]string{
		{"log", "--since", "log1.x", "--cluster", "E1"},
		{"log", "--since", "log1.x", "--text", "Exception in Verse.Pawn.Tick"},
	} {
		out, code := e.Run(argv...)
		if code != cmds.ExitUsage || !strings.Contains(out, "not with --cluster or --text") {
			t.Errorf("archo %s: exit %d\n%s", strings.Join(argv, " "), code, out)
		}
	}
}

// 13 §4.2 "Analysis parameter": --game-version must look like 1.6 (else a usage error, exit
// 2), and the game version is restored after the command.
func TestRule13GameVersionCheckedAndRestored(t *testing.T) {
	t.Parallel()
	e := rule13Env(t)
	for _, bad := range []string{"1", "1.6.4633", "v1.6"} {
		out, code := e.Run("def", "--game-version", bad)
		if code != cmds.ExitUsage || !strings.Contains(out, "--game-version must look like 1.6") {
			t.Errorf("--game-version %s: exit %d\n%s", bad, code, out)
		}
	}
	e.Run("def", "ThingDef/Nothing", "--game-version", "1.4")
	if e.App.GameVersion != "" {
		t.Errorf("after the command the game version is still %q", e.App.GameVersion)
	}
}

// 13 §4.1: `archo <command> --help` prints the usage line, the summary and every flag with
// its help text (13 §4.2: the help is each flag's description).
func TestRule13CommandHelpListsEveryFlag(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for _, c := range cmds.Commands() {
		argv := append(strings.Fields(c.Name), "--help")
		out, code := e.Run(argv...)
		if code != cmds.ExitOK || !strings.HasPrefix(out, c.Usage()) || !strings.Contains(out, c.Summary) {
			t.Errorf("archo %s --help: exit %d\n%s", c.Name, code, out)
			continue
		}
		for _, f := range c.Flags {
			if !strings.Contains(out, "--"+f.Name) || !strings.Contains(out, f.Help) {
				t.Errorf("archo %s --help leaves out --%s %q", c.Name, f.Name, f.Help)
			}
		}
	}
}

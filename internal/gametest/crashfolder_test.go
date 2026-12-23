package gametest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestRule20CrashFolderStaysInTheRun: a 1.7 game that a test run stops leaves nothing in the
// player's LocalLow: the folder its crash handler keeps while it runs is in the run directory,
// whatever ends the game, RimArcho's own death included, since nothing has to clean up
// (20 §2).
func TestRule20CrashFolderStaysInTheRun(t *testing.T) {
	t.Parallel()
	o := testOptions(t, "pending", true)
	o.UntilExit, o.Timeout = true, 30*time.Second
	pending := filepath.Join(o.RunDir, "Crashes", ".pending")
	o.Watch = func() string {
		if found, _ := filepath.Glob(filepath.Join(pending, "*", "context.json")); len(found) == 1 {
			return "hung"
		}
		return ""
	}
	r, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	assertResult(t, o, r, "hung")
}

// The user's own setting gives way for the game's process, once: a game on its own desktop
// gets the list without duplicates removed.
func TestKeepCrashFolderReplacesTheUsersSetting(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmd := testhide.Cmd(exec.Command("game"))
	cmd.Env = []string{"A=1", "dotnet_dbgminidumpname=elsewhere"}
	if err := keepCrashFolder(cmd, dir); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, kv := range cmd.Env {
		if k, v, _ := strings.Cut(kv, "="); strings.EqualFold(k, crashFolderVar) {
			got = append(got, v)
		}
	}
	if len(got) != 1 || got[0] != filepath.Join(dir, "Crashes", ".pending", "%p", "crash.dmp") || cmd.Env[0] != "A=1" {
		t.Fatalf("environment %q", cmd.Env)
	}
}

// pendingHelper stands in for 1.7's start: it makes its crash folder where the setting says.
func pendingHelper() {
	dir := filepath.Dir(strings.ReplaceAll(os.Getenv(crashFolderVar), "%p", "4242"))
	if filepath.Base(filepath.Dir(dir)) != ".pending" || os.MkdirAll(dir, 0o755) != nil ||
		os.WriteFile(filepath.Join(dir, "context.json"), []byte("{}"), 0o644) != nil {
		os.Exit(92)
	}
}

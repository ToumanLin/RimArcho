package app_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
)

// TestRule20TestRunNeedsADisplay: on Linux a test run with no graphical desktop (over ssh, no
// DISPLAY or WAYLAND_DISPLAY) is refused at once and says so, before it takes the game or
// starts it (20 §2; regression 2026-12-11 L1 bug 5: the game started, crashed with "No display
// to connect to", and the report blamed no Mod). With a display it goes on.
func TestRule20TestRunNeedsADisplay(t *testing.T) {
	e := testRunEnv(t)
	e.App.Detect = env.DetectOptions{GOOS: "linux", Home: e.Root, SteamRoots: []string{e.Steam}, ManualRoots: []string{}, SkipRegistry: true}
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	started := false
	game := e.App.TestGameStart
	e.App.TestGameStart = func(c *exec.Cmd) error { started = true; return game(c) }
	_, err := e.App.TestRun(context.Background(), app.TestRunOptions{})
	if err == nil || !strings.Contains(err.Error(), "needs a graphical desktop") || started {
		t.Fatalf("no display: %v (started %v)", err, started)
	}
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	if _, err := e.App.TestRun(context.Background(), app.TestRunOptions{}); err != nil && strings.Contains(err.Error(), "graphical desktop") {
		t.Fatalf("with a display: %v", err)
	}
}

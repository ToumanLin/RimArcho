package cmds

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 20 §2 "Not tested": a stalled run that is not a timeout prints a stalled: line; a timeout
// carries the stall in its NOT TESTED line instead.
func TestRule20StalledLine(t *testing.T) {
	stall := "the log did not grow for 70 s; the game window may have been paused"
	menu := testRunDoc(&app.TestRunReport{Env: "e", Plan: "p", Status: "menu", Stalled: stall}).String()
	if !strings.Contains(menu, "stalled: "+stall) {
		t.Fatalf("menu run:\n%s", menu)
	}
	timeout := testRunDoc(&app.TestRunReport{Env: "e", Plan: "p", Status: "timeout", Stalled: stall, NotTested: "the game did not reach the main menu within 600 s; " + stall}).String()
	if strings.Contains(timeout, "stalled: ") || strings.Count(timeout, stall) != 1 {
		t.Fatalf("timeout:\n%s", timeout)
	}
}

package cli

import (
	"io"
	"os"
	"strconv"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// rule169w2Child marks the test binary's run as the "updated archo" that restartTUI starts.
const rule169w2Child = "RIMARCHO_RULE169W2_CHILD"

// TestRule169RestartChild is the stand-in for the updated archo: it exits 42 when it was
// started with the old process's pid in app.UpdatedFromEnv and the old arguments.
func TestRule169RestartChild(t *testing.T) {
	if os.Getenv(rule169w2Child) == "" {
		t.Skip("run by TestRule169RestartTUISameTerminal")
	}
	if os.Getenv(app.UpdatedFromEnv) != os.Getenv(rule169w2Child) || os.Args[len(os.Args)-1] != "--rule169w2-arg" {
		os.Exit(3)
	}
	os.Exit(42)
}

// 16 §9.1, 17 §5.1: after an update the TUI starts the new archo in the same terminal with
// the same arguments, waits for it and returns its exit code (cli.restartTUI).
func TestRule169RestartTUISameTerminal(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(rule169w2Child, strconv.Itoa(os.Getpid()))
	if code := restartTUI(exe, []string{"-test.run=^TestRule169RestartChild$", "--", "--rule169w2-arg"}, io.Discard); code != 42 {
		t.Fatalf("exit code %d, want the new archo's 42", code)
	}
}

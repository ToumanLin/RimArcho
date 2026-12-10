package opener

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// The test binary stands in for the opener: OPENER_TEST_EXIT says how it ends.
func TestMain(m *testing.M) {
	switch os.Getenv("OPENER_TEST_EXIT") {
	case "":
		os.Exit(m.Run())
	case "fail":
		os.Stderr.WriteString("gio: steam://url/x: no handler\nsecond line\n")
		os.Exit(4)
	case "ok":
		os.Exit(0)
	case "hang":
		time.Sleep(10 * time.Second)
		os.Exit(0)
	}
}

func opener(t *testing.T, how string) *exec.Cmd {
	cmd := hide.Cmd(exec.Command(os.Args[0]))
	cmd.Env = append(os.Environ(), "OPENER_TEST_EXIT="+how)
	return cmd
}

// TestOpenerFailureIsReported: an opener that exits with a failure (xdg-open with no
// handler for the link) is an error with its status and first error line, not "opened";
// one that exits 0, or is still running after the grace time, opened it (linux-vm-d,
// 2026-12-10: a failed xdg-open said "opened the Steam page").
func TestOpenerFailureIsReported(t *testing.T) {
	err := run(opener(t, "fail"), 5*time.Second)
	if err == nil || !strings.Contains(err.Error(), "exit status 4") || !strings.Contains(err.Error(), "no handler") || strings.Contains(err.Error(), "second line") {
		t.Fatalf("failed opener: %v", err)
	}
	if err := run(opener(t, "ok"), 5*time.Second); err != nil {
		t.Fatalf("opener that succeeded: %v", err)
	}
	start := time.Now()
	hang := opener(t, "hang")
	err = run(hang, 200*time.Millisecond)
	hang.Process.Kill()
	if err != nil || time.Since(start) > 5*time.Second {
		t.Fatalf("opener still running: %v after %v", err, time.Since(start))
	}
	if err := run(hide.Cmd(exec.Command("rimarcho-no-such-opener")), time.Second); err == nil {
		t.Fatal("missing opener: no error")
	}
}

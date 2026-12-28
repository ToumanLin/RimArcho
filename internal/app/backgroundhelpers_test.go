package app

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// TestBackgroundHelperChild is the child of TestSelfUpdateStopsOwnBackgroundHelpers: a
// background helper that would run long.
func TestBackgroundHelperChild(t *testing.T) {
	if os.Getenv("RIMARCHO_TEST_BG_HELPER") == "" {
		t.Skip("child of TestSelfUpdateStopsOwnBackgroundHelpers")
	}
	time.Sleep(30 * time.Second)
}

// TestSelfUpdateStopsOwnBackgroundHelpers: the window's own `--background` children (a
// security read after a scan) are not "other RimArcho" a self-update waits for: they are
// not listed and the update stops them, and their caller hears ErrHelperStopped, so the
// read ends as "the rest after the next scan" (17 §5.1; linux-vm-d, 2026-12-10: "1 other
// RimArcho are open" was its own `security --scan --background`).
func TestSelfUpdateStopsOwnBackgroundHelpers(t *testing.T) {
	t.Setenv("RIMARCHO_TEST_BG_HELPER", "1")
	type result struct {
		err error
	}
	done := make(chan result, 1)
	go func() {
		// "--" ends the test binary's flags; "--background" marks the helper as childProgress sees it
		_, err := childProgress(context.Background(), os.Args[0], t.TempDir(), "", []string{"-test.run=^TestBackgroundHelperChild$", "-test.count=1", "--", "--background"}, nil)
		done <- result{err}
	}()
	var pid int
	for deadline := time.Now().Add(10 * time.Second); pid == 0; {
		backgroundHelpers.mu.Lock()
		for p := range backgroundHelpers.procs {
			pid = p
		}
		backgroundHelpers.mu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("the helper never started")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !backgroundHelpers.has(pid) {
		t.Fatal("a running helper is not known")
	}
	backgroundHelpers.stop()
	select {
	case r := <-done:
		if !errors.Is(r.err, ErrHelperStopped) {
			t.Fatalf("stopped helper: %v, want ErrHelperStopped", r.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the helper was not stopped")
	}
	if backgroundHelpers.has(pid) {
		t.Fatal("an ended helper is still listed")
	}
}

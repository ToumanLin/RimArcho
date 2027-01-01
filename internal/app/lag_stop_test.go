package app

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// The test binary stands in for `archo lag`: as the child it starts a grandchild that keeps
// the output pipe open (as a process the game starts does), then waits to be killed.
func init() {
	switch os.Getenv("ARCHO_TEST_LAG_HELPER") {
	case "child":
		g := hide.Cmd(exec.Command(os.Args[0]))
		g.Env = append(os.Environ(), "ARCHO_TEST_LAG_HELPER=grandchild")
		g.Stdout, g.Stderr = os.Stdout, os.Stderr
		if g.Start() == nil {
			os.Stdout.WriteString("step: start\n")
		}
		time.Sleep(time.Minute)
		os.Exit(0)
	case "grandchild":
		time.Sleep(20 * time.Second)
		os.Exit(0)
	}
}

// TestRule19LagStopReturnsWithPipeHeld: 19 §10: a stopped analysis ends even when a process
// the game started still holds the child's output open; the window hears that it ended
// (VM 2026-12-15 Linux bug 1: the card stayed "running" after Stop).
func TestRule19LagStopReturnsWithPipeHeld(t *testing.T) {
	t.Setenv("ARCHO_TEST_LAG_HELPER", "child")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- childSteps(ctx, os.Args[0], t.TempDir(), []string{"lag", "save"}, func(string) bool { return false })
	}()
	time.Sleep(1500 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a stopped analysis reported success")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("childSteps did not return within 10 s of the stop")
	}
}

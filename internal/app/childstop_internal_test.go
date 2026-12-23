package app

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// AlikeLists is alikeLists, for the tests.
var AlikeLists = alikeLists

// TestChildStopHelper is the child of TestChildAskedToStop: it keeps something once asked.
func TestChildStopHelper(t *testing.T) {
	file := os.Getenv("ARCHO_CHILD_STOP_FILE")
	if file == "" {
		return
	}
	fmt.Println("running")
	select {
	case <-StopOnStdin(context.Background()).Done():
	case <-time.After(30 * time.Second):
		os.Exit(3)
	}
	time.Sleep(200 * time.Millisecond) // a kill would come first
	if err := os.WriteFile(file, []byte("kept"), 0o644); err != nil {
		os.Exit(4)
	}
	os.Exit(1)
}

// TestChildAskedToStop: a child that is asked to stop ends by itself and keeps what it has;
// it is not killed first (Stop of a settings recording, VM 2026-12-23).
func TestChildAskedToStop(t *testing.T) {
	file := t.TempDir() + "/kept.txt"
	t.Setenv("ARCHO_CHILD_STOP_FILE", file)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	began := time.Now()
	err = childStepsStop(ctx, exe, t.TempDir(), []string{"-test.run=^TestChildStopHelper$"}, func(l string) bool {
		if l == "running" {
			stop()
		}
		return true
	}, true)
	if err == nil || ctx.Err() == nil {
		t.Fatalf("a stopped child: %v", err)
	}
	if b, _ := os.ReadFile(file); string(b) != "kept" {
		t.Fatalf("the child was killed before it kept what it had (%v, %v)", err, time.Since(began))
	}
	if d := time.Since(began); d > askedStopWait {
		t.Fatalf("the stop took %v", d)
	}
}

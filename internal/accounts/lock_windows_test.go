//go:build windows

package accounts

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestRule11LockWaitsForAnotherProcess: a second RimArcho process waits for the lock a first
// one holds. It ended with a panic instead: Windows answers "already exists" for a mutex
// another process has open (VM round of 1.3.3: the window vanished when a check ran beside it).
func TestRule11LockWaitsForAnotherProcess(t *testing.T) {
	if p := os.Getenv("RIMARCHO_TEST_LOCK"); p != "" {
		Lock(p)()
		return
	}
	p := filepath.Join(t.TempDir(), "x")
	unlock := Lock(p)
	c := hide.Cmd(exec.Command(os.Args[0], "-test.run=^TestRule11LockWaitsForAnotherProcess$"))
	c.Env = append(os.Environ(), "RIMARCHO_TEST_LOCK="+p)
	if err := c.Start(); err != nil {
		unlock()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		unlock()
		t.Fatal("the second process did not wait: ", err)
	case <-time.After(700 * time.Millisecond):
	}
	unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

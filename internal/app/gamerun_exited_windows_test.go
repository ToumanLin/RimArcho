package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// A game that exits while the processes are read does not count as one that cannot be
// checked: a launch right after closing the game is not refused (09 §4).
func TestWindowsExitingGameIsNotUnknown(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "rimworldexiting.exe")
	if err := os.WriteFile(exe, sleeperProgram(t), 0o700); err != nil {
		t.Fatal(err)
	}
	match := func(name []uint16) bool {
		for i, r := range "rimworldexiting" {
			if name[i] != uint16(r) {
				return false
			}
		}
		return true
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				cmd := testhide.Cmd(exec.Command(exe))
				if cmd.Start() == nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
			}
		})
	}
	bad := 0
	for range 150 {
		if _, complete := listProcessesKnown(match, true); !complete {
			bad++
		}
	}
	close(stop)
	wg.Wait()
	if bad > 0 {
		t.Errorf("%d of 150 reads called an exited game unknown", bad)
	}
}

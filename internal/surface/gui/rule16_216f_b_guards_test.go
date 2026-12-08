//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §2.16: the frontend cases in testdata/rule16_216f-b-guards.mjs (an opened operation row
// shows what, origin with an agent's in the accent, path, why, where to get it back and the
// steps; never an undo button).
func TestRule16216FBFrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_216f-b-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_216f-b-guards.mjs: %v\n%s", err, out)
	}
}

// 16 §2.16.1 W11: a GUI sort refused by another writer retries every 300 ms up to 30 s
// (TestSortWaitsForAnotherWriter covers the waiting status and the sort going through).
func TestRule162161FBSortBusyTimings(t *testing.T) {
	if sortBusyRetry != 300*time.Millisecond || sortBusyWait != 30*time.Second {
		t.Fatalf("sort retries every %v up to %v; want 300ms up to 30s", sortBusyRetry, sortBusyWait)
	}
}

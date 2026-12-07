//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 18 §2 (the lists do not wait for BarFilter while the bar filters nothing):
// testdata/rule18-guards.mjs, run on its own so it needs no entry in frontendNodeSuites.
func TestRule18FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule18-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule18-guards.mjs: %v\n%s", err, out)
	}
}

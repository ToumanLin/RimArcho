//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §3.1 rule 11 (page history: back and forward, 50 visits, layers first, no game switch,
// one step per side-button press) and 16 §3.10 (off / on switches and dropdowns by keyboard):
// testdata/rule16_3-guards.mjs, run on its own so it needs no entry in frontendNodeSuites.
func TestRule163FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_3-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_3-guards.mjs: %v\n%s", err, out)
	}
}

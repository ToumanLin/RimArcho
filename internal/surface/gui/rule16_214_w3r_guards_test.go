//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §2.14 (Feedback): testdata/rule16_214-w3r-guards.mjs, run on its own so it needs no
// entry in frontendNodeSuites. Each case's comment states its rule.
func TestRule16214W3rFrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_214-w3r-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_214-w3r-guards.mjs: %v\n%s", err, out)
	}
}

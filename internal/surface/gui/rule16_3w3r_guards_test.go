//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestRule163w3rFrontendGuards: 16 §3.1 rule 12 (the middle ellipsis keeps up to three
// leading and four trailing directories) and 16 §3.5 (a focused button keeps its own enter
// and space; the editor's verb keys; Menu and shift+F10 open the context menu):
// testdata/rule16_3w3r-guards.mjs.
func TestRule163w3rFrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_3w3r-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_3w3r-guards.mjs: %v\n%s", err, out)
	}
}

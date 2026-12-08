//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §3.1 rule 11 (back during a read keeps the page for forward; deleted plans, ended
// guides and the uninstall lock), 16 §3.1 rule 9 (the key echo's button) and 16 §3.5 (the
// command panel keeps its draft and output; its keys) and 16 §3.4 (a click never scrolls
// its column, #60): testdata/rule16_3w2-guards.mjs.
func TestRule163W2FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_3w2-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_3w2-guards.mjs: %v\n%s", err, out)
	}
}

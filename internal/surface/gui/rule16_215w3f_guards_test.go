//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestRule16215W3fFrontendGuards: 16 §2.15: a preview's language pick writes nothing; Add
// Game Config offers the current config's lists and "New empty list": testdata/rule16_215w3f-guards.mjs.
func TestRule16215W3fFrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_215w3f-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_215w3f-guards.mjs: %v\n%s", err, out)
	}
}

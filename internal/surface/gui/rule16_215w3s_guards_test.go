//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestRule16215W3sFrontendGuards: 16 §2.8, §2.15: Add game config and Backup the game
// installation are pages of the Game config section, not the first-run guide; both end on
// Overview with the new config, and a backup switches nothing: testdata/rule16_215w3s-guards.mjs.
func TestRule16215W3sFrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_215w3s-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_215w3s-guards.mjs: %v\n%s", err, out)
	}
}

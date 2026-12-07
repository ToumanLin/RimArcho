//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestRule162W2FrontendGuards runs testdata/rule16-2w2-guards.mjs: 16 §2.11 Saves page
// rules (search, relisting, Copy) on a synthetic listing.
func TestRule162W2FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16-2w2-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16-2w2-guards.mjs: %v\n%s", err, out)
	}
}

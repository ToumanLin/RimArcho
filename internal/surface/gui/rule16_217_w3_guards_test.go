//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §2.17 All lists (the new-list form while it submits) and 16 §2.18 Import (a manager's
// .exe chosen): testdata/rule16_217-w3-guards.mjs and testdata/rule16_218-w3-guards.mjs,
// run on their own so they need no entry in frontendNodeSuites.
func TestRule16217W3FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	for _, f := range []string{"testdata/rule16_217-w3-guards.mjs", "testdata/rule16_218-w3-guards.mjs"} {
		if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", f)).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", f, err, out)
		}
	}
}

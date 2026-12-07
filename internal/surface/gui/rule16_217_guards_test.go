//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §2.17 All lists (heading, rows, versions, followed collections, share, export, keys and
// the new / import form) and 16 §2.18 Import (hint line, comparison, buttons, drops, packs,
// managers): testdata/rule16_217-guards.mjs and testdata/rule16_218-guards.mjs, run on their own
// so they need no entry in frontendNodeSuites.
func TestRule16217FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	for _, f := range []string{"testdata/rule16_217-guards.mjs", "testdata/rule16_218-guards.mjs"} {
		if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", f)).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", f, err, out)
		}
	}
}

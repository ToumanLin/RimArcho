//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §2.14 (Settings: the opening group, keys, deep links, the cached motion choice) and
// 16 §2.15 (no drop before the guide's Import step): testdata/rule16_214-guards.mjs and
// rule16_215-guards.mjs, run on their own so they need no entry in frontendNodeSuites.
func TestRule16214FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	for _, suite := range []string{"testdata/rule16_214-guards.mjs", "testdata/rule16_215-guards.mjs"} {
		if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", suite)).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", suite, err, out)
		}
	}
}

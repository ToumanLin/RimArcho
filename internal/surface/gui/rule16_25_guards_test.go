//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §2.5 (the sorting rules fold, the problems button, editor and looks keys, Disabled tag
// groups, the looks gallery and editor, refusals), 16 §2.6 (the build page) and 16 §2.7 (a
// pack's page): testdata/rule16_25-guards.mjs, run on its own so it needs no entry in
// frontendNodeSuites. Each case's comment states its rule.
func TestRule1625FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_25-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_25-guards.mjs: %v\n%s", err, out)
	}
}

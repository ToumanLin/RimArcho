//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 07 §7.1 (a collection's import has a follow choice, on by default, passed to
// ImportFollow): testdata/rule07-guards.mjs, run on its own so it needs no entry in
// frontendNodeSuites.
func TestRule07FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule07-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule07-guards.mjs: %v\n%s", err, out)
	}
}

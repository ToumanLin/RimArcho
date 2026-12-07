//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §2.1 (the new-log read's retry waits): testdata/rule16_21w3f-guards.mjs.
func TestRule1621w3fFrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_21w3f-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_21w3f-guards.mjs: %v\n%s", err, out)
	}
}

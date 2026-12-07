//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §2.5: the sidebar's in-game dot marks the plan in ModsConfig.xml only when there are
// several plans; testdata/rule16_25w3s101125-guards.mjs, run on its own so it needs no
// entry in frontendNodeSuites.
func TestRule1625W3FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	f := "testdata/rule16_25w3s101125-guards.mjs"
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", f)).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", f, err, out)
	}
}

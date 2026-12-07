//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 10 §4 (an opened .archopack is unpacked, any other file goes to the import preview) and
// 11 §2.2 (the import page's "subscribe all" adds to no list): testdata/rule10-11-guards.mjs.
// 11 §3 "The window" (the corner card's password or code field, sign in / send code, type it
// myself, the field emptied when sent): testdata/rule11-guards.mjs. Both run on their own,
// so they need no entry in frontendNodeSuites.
func TestRule10And11FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	for _, f := range []string{"testdata/rule10-11-guards.mjs", "testdata/rule11-guards.mjs"} {
		if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", f)).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", f, err, out)
		}
	}
}

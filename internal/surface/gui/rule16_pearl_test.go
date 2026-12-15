//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §6 (the status bar's state mark): Pearl (js/pearl.js) is one fixed 16 px box before
// the sentence, the same in every state, so a change of state never moves the bar; the
// status kinds map to her states (busy: scan, load or sync by the work; ok done; fail
// error; warn its own mark; nothing idle); she draws no frame at rest, none while the
// window is hidden, at most 30 a second while busy, and a still with reduced motion.
// testdata/pearl.mjs, run on its own so it needs no entry in frontendNodeSuites.
func TestRule16StatusPearl(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--test", "--test-reporter=../../../scripts/quiet-reporter.mjs", "testdata/pearl.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("pearl.mjs: %v\n%s", err, out)
	}
}

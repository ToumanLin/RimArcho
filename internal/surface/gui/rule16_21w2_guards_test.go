//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §2.1 (sub-entries, layout toggle and its keys, Feedback and Background tasks rows, the
// update button) and 16 §2.3 (Launch: tags, markers, clicks, switching, save, launch, the
// problem line's ×, keys, the top-right lines): testdata/rule16_21w2-guards.mjs, run on its
// own so it needs no entry in frontendNodeSuites.
func TestRule1621FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_21w2-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_21w2-guards.mjs: %v\n%s", err, out)
	}
}

// 16 §2.4 "Errors from last run": API.Live sends a run's first 50 items.
func TestRule1621LiveShownIs50(t *testing.T) {
	if liveShown != 50 {
		t.Fatalf("liveShown = %d, want 50", liveShown)
	}
}

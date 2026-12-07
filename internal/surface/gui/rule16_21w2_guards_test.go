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

// rule1621Suite runs one node suite of testdata on its own (no entry in frontendNodeSuites).
func rule1621Suite(t *testing.T, file string) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/"+file)).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", file, err, out)
	}
}

// 16 §2.2 (status line roles, undo, busy starts, hints, breadcrumbs, page actions):
// testdata/rule16_22-guards.mjs.
func TestRule1622FrontendGuards(t *testing.T) { rule1621Suite(t, "rule16_22-guards.mjs") }

// 16 §2.3 (last game line marks, memory at launch and its dialog, start directly, the switch's
// write lock, the backdrop dropped off Launch): testdata/rule16_23-guards.mjs.
func TestRule1623FrontendGuards(t *testing.T) { rule1621Suite(t, "rule16_23-guards.mjs") }

// 16 §2.4 (Can it run: verdict, checked line, corpus chip, memory block, last save card,
// elsewhere links, page actions, keys, shut groups, items, links panel, focus reads):
// testdata/rule16_24-guards.mjs.
func TestRule1624FrontendGuards(t *testing.T) { rule1621Suite(t, "rule16_24-guards.mjs") }

// 16 §2.4 "Errors from last run": API.Live sends a run's first 50 items.
func TestRule1621LiveShownIs50(t *testing.T) {
	if liveShown != 50 {
		t.Fatalf("liveShown = %d, want 50", liveShown)
	}
}

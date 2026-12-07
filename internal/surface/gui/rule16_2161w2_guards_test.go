//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §2.16 (Steam credit prompt: esc or a failed answer is no answer):
// testdata/rule16_216-guards.mjs, run on its own so it needs no entry in frontendNodeSuites.
func TestRule16216FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_216-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_216-guards.mjs: %v\n%s", err, out)
	}
}

// 16 §2.16.1 W01: a GUI page session waits 200 ms for a running analysis, then shows what is
// ready while the analysis goes on.
func TestRule162161PageAnalysisWait(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	api := NewAPI(e.App, nil)
	t.Cleanup(api.Close)
	api.mu.Lock()
	r, err := api.pageReader()
	api.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if r.AnalyzeWait != 200*time.Millisecond {
		t.Fatalf("a page waits %v for the analysis, want 200 ms", r.AnalyzeWait)
	}
}

// 16 §2.16.1 W04: closing the window waits at most 3 s for automatic maintenance and 3 s for the
// credit runner, each timeout on its own, and then goes on closing.
func TestRule162161CloseWaitsAreBounded(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	api := NewAPI(e.App, nil)
	api.autoWG.Add(1)   // a maintenance round that ignores cancellation
	api.creditWG.Add(1) // a credit runner that ignores cancellation
	start := time.Now()
	api.Close()
	took := time.Since(start)
	if took < 6*time.Second || took > 9*time.Second {
		t.Fatalf("closing took %v with both hung, want 3 s + 3 s", took)
	}
}

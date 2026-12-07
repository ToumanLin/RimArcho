//go:build windows || cgo

package gui

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestRule162W2FrontendGuards runs the wave-2 rule suites testdata/rule16-2w2-*.mjs (16 §2.9
// library, tags, updates, change notes, file search, Mod settings, §2.10 game log, §2.11
// review and saves, §2.13 textures) in one node process on synthetic data.
func TestRule162W2FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	files, err := filepath.Glob("testdata/rule16-2w2-*.mjs")
	if err != nil || len(files) == 0 {
		t.Fatalf("no rule16-2w2 suites: %v", err)
	}
	args := append([]string{"--experimental-vm-modules", "--test"}, files...)
	if out, err := hide.Cmd(exec.Command(node, args...)).CombinedOutput(); err != nil {
		t.Fatalf("rule16-2w2 suites: %v\n%s", err, out)
	}
}

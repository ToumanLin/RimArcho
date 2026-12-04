package speccheck

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestSpecReferences: every `NN §x.y` reference and every link into docs/specs, in tracked
// files, points at a section that exists (specs/README "References"). The rule lives in
// scripts/docs-refs/refs.cjs, which a renumbering also uses; this runs its check.
func TestSpecReferences(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed: run `node scripts/docs-refs/refs.cjs check` where it is")
	}
	cmd := exec.Command(node, filepath.Join("scripts", "docs-refs", "refs.cjs"), "check")
	cmd.Dir = Root()
	out, err := hide.Cmd(cmd).CombinedOutput()
	if err != nil {
		t.Errorf("specs/README \"References\": references or spec links point nowhere; fix the reference or the heading:\n%s", out)
	}
}

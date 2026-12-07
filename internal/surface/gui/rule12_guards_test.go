//go:build windows || cgo

package gui

import (
	"os/exec"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 12 §3.4: the window keeps review pages for the two contexts used most recently; a third
// drops the pages of the one used least recently, all its colonies with it.
func TestRule12ReviewPagesForTwoContexts(t *testing.T) {
	r := &reviewState{pages: map[string]reviewEntry{}}
	r.keep("A", "*", reviewEntry{stamp: "a"})
	r.keep("A", "k1", reviewEntry{stamp: "a1"})
	r.keep("B", "*", reviewEntry{stamp: "b"})
	r.keep("A", "k2", reviewEntry{stamp: "a2"}) // A used last: B is the oldest now
	r.keep("C", "*", reviewEntry{stamp: "c"})
	for key, want := range map[string]bool{"A\x00*": true, "A\x00k1": true, "A\x00k2": true, "B\x00*": false, "C\x00*": true} {
		if _, ok := r.pages[key]; ok != want {
			t.Errorf("page %q kept %v, want %v", key, ok, want)
		}
	}
}

// 12 §1.2 (autosaves labelled), 12 §1.7 (the saves read again on open and when the game
// exits), 12 §4.3 (the unchecked group's "make a list from this save and analyse it") and
// 12 §4.8 (every Game Config's saves listed, the filter narrowing them): the saves page's
// testdata/rule12-guards.mjs, run on its own so it needs no entry in frontendNodeSuites.
func TestRule12FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule12-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule12-guards.mjs: %v\n%s", err, out)
	}
}

//go:build windows || cgo

package gui

import "testing"

// 16 §7.1 "Archo off" (ui.archo.motion off; testdata/rule16_archooff.mjs, each case states its
// place): no figure node anywhere (sidebar, status bar, start-up screen, loading cards, the
// guide, the pages' placements), the boxes that held her close up, q opens nothing, and the
// guide asks the switch among its look choices.
func TestRule16ArchoOff(t *testing.T) {
	t.Parallel()
	rule164W2Node(t, "testdata/rule16_archooff.mjs")
}

//go:build windows || cgo

package gui

import "testing"

// 16 §7.1 "Quick buttons", §2.14 (testdata/rule16_archoquick.mjs, each case states its rule):
// Archo's buttons on an arc over her head (close, apart, inside the window, turned away from an
// edge), the touch hold (0.5 s presses her head, 1 s opens them), their keys, one Archo at a
// time, and the settings list that picks and orders them.
func TestRule16ArchoQuickButtons(t *testing.T) {
	t.Parallel()
	rule164W2Node(t, "testdata/rule16_archoquick.mjs")
}

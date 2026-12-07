//go:build windows || cgo

package gui

import "testing"

// 16 §4.1 (the action area's lines and vote, the version notice, copy icons, the can do row,
// stand-in wording, alias and note keys, the editor's copies, no Can it run in compact
// details, late parts, inert details, full-screen vote and field buttons):
// testdata/rule16_4w3a.mjs, run on its own so it needs no entry in frontendNodeSuites.
func TestRule164W3AFrontendGuards(t *testing.T) {
	t.Parallel()
	rule164W2Node(t, "testdata/rule16_4w3a.mjs")
}

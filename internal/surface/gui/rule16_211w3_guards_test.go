//go:build windows || cgo

package gui

import "testing"

// 16 §2.11: finished review pages are kept per context, the two used most recently; a third
// context drops the pages of the one used least recently.
func TestRule16211W3ReviewKeepsTwoContexts(t *testing.T) {
	r := &reviewState{pages: map[string]reviewEntry{}}
	r.keep("a", "*", reviewEntry{stamp: "1"})
	r.keep("b", "*", reviewEntry{stamp: "1"})
	r.keep("a", "c1", reviewEntry{stamp: "1"}) // a is now the most recent
	r.keep("c", "*", reviewEntry{stamp: "1"})
	for key, want := range map[string]bool{"a\x00*": true, "a\x00c1": true, "b\x00*": false, "c\x00*": true} {
		if _, ok := r.pages[key]; ok != want {
			t.Fatalf("page %q kept %v, want %v (pages %v)", key, ok, want, r.pages)
		}
	}
}

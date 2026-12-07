package app

import "testing"

// 16 §4.4: at most two images are decoded at once (TestDecodeSlots checks that the slots
// hold; this pins their number).
func TestRule164W3FTwoDecodeSlots(t *testing.T) {
	if n := cap(decodeSlots); n != 2 {
		t.Fatalf("%d decode slots, want 2", n)
	}
}

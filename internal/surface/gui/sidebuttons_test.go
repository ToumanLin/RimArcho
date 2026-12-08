//go:build windows || cgo

package gui

import "testing"

func TestSideStep(t *testing.T) {
	const press, double, triple, release = 4, 5, 6, 7
	for _, tc := range []struct {
		eventType, button uint32
		step              int
		swallow           bool
	}{
		{press, 8, -1, true},
		{press, 9, 1, true},
		{double, 8, 0, true}, // a quick second press already sent its own GDK_BUTTON_PRESS
		{triple, 9, 0, true},
		{release, 8, 0, true},
		{press, 1, 0, false},
		{press, 3, 0, false}, // the right button stays the page's (its own menu, 16 §8.5)
		{double, 1, 0, false},
	} {
		step, swallow := sideStep(tc.eventType, tc.button)
		if step != tc.step || swallow != tc.swallow {
			t.Errorf("sideStep(%d, %d) = %d, %v; want %d, %v", tc.eventType, tc.button, step, swallow, tc.step, tc.swallow)
		}
	}
}

// TestMacSideStep: on macOS back (button 3) and forward (4) step once per press and are
// swallowed on press and release; the middle button and other events stay the page's
// (16 §3.1 rule 11).
func TestMacSideStep(t *testing.T) {
	const leftDown, down, up = 1, 25, 26
	for _, tc := range []struct {
		eventType uint64
		button    int64
		step      int
		swallow   bool
	}{
		{down, 3, -1, true},
		{down, 4, 1, true},
		{up, 3, 0, true},
		{up, 4, 0, true},
		{down, 2, 0, false}, // the middle button
		{up, 2, 0, false},
		{down, 5, 0, false},
		{leftDown, 3, 0, false},
	} {
		step, swallow := macSideStep(tc.eventType, tc.button)
		if step != tc.step || swallow != tc.swallow {
			t.Errorf("macSideStep(%d, %d) = %d, %v; want %d, %v", tc.eventType, tc.button, step, swallow, tc.step, tc.swallow)
		}
	}
}

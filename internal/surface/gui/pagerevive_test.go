//go:build windows || cgo

package gui

import (
	"testing"
	"time"
)

// TestRule16LinuxPageLoadedAgain: 16 §8.2: when WebKitGTK's page process ends, the window
// loads the page again, at most three times in five minutes; then it asks the player instead
// of reloading for ever, and their "Load the window again" starts the count anew (Linux VM,
// 1.3.3 item 4g: the window stayed blank for good).
func TestRule16LinuxPageLoadedAgain(t *testing.T) {
	var r pageRevival
	at := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for i := range reviveLimit {
		if !r.ended(at.Add(time.Duration(i) * time.Second)) {
			t.Fatalf("end %d: not loaded again", i+1)
		}
	}
	if r.ended(at.Add(10 * time.Second)) {
		t.Fatal("a crash loop reloads for ever")
	}
	r.asked()
	if !r.ended(at.Add(11 * time.Second)) {
		t.Fatal("not loaded again after the player asked for it")
	}

	var rare pageRevival
	for i := range 20 { // one now and then is always answered
		if !rare.ended(at.Add(time.Duration(i) * reviveWithin / 2)) {
			t.Fatalf("rare end %d: not loaded again", i+1)
		}
	}
}

package gui

import (
	"testing"
	"time"
)

// TestRule17W3AReaderIdleFiveMinutes: 17 §7.3: a page reader is due to close after 5 unused
// minutes, and not before.
func TestRule17W3AReaderIdleFiveMinutes(t *testing.T) {
	var u idleUse
	u.touch(func() {})
	defer u.stop()
	if u.due() {
		t.Fatal("due right after use")
	}
	u.last = time.Now().Add(-5*time.Minute + time.Second)
	if u.due() {
		t.Error("due before 5 unused minutes")
	}
	u.last = time.Now().Add(-5*time.Minute - time.Second)
	if !u.due() {
		t.Error("not due after 5 unused minutes")
	}
}

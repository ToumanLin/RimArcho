package onewindow

import (
	"os"
	"testing"
	"time"
)

// home gives a data folder with a socket folder of its own.
func home(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ow") // short: a socket's path is limited
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for _, k := range []string{"TMP", "TEMP", "TMPDIR", "XDG_RUNTIME_DIR"} {
		t.Setenv(k, dir)
	}
	return dir
}

// TestRule16SecondStartShowsTheWindow: 16 §8.1: a second start of RimArcho on the same data
// folder brings the open window forward and ends; it opens a window of its own when none is
// open, when the open one is closing or its thread hangs, and on another data folder.
func TestRule16SecondStartShowsTheWindow(t *testing.T) {
	h := home(t)
	first, open := Claim(h)
	if open || first == nil {
		t.Fatalf("the first start: %v, open %v", first, open)
	}
	defer first.Close()

	// while the window is being made: the second start ends, the window comes when it is there
	if _, open := Claim(h); !open {
		t.Error("a start while the window is being made opened another")
	}
	came := make(chan bool, 4)
	first.OnShow(func(done func()) { came <- true; done() })
	select {
	case <-came:
	case <-time.After(5 * time.Second):
		t.Fatal("the window did not come forward once it was there")
	}

	if w, open := Claim(h); !open || w != nil || len(came) != 1 {
		t.Errorf("the second start: %v, open %v, came %d", w, open, len(came))
	}
	other, open := Claim(t.TempDir())
	if open || other == nil {
		t.Errorf("another data folder: %v, open %v", other, open)
	}
	other.Close()

	first.OnShow(func(func()) {}) // hangs
	if _, open := Claim(h); open {
		t.Error("a window that hangs held the second start back")
	}
	first.Close()
	first.Close()
	next, open := Claim(h)
	if open || next == nil {
		t.Errorf("after closing: %v, open %v", next, open)
	}
	next.Close()
}

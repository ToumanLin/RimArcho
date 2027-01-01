package app

import (
	"os"
	"path/filepath"
	"testing"
)

// 20 §2 "Resident sessions": a supervisor that looks at any moment sees no stop file or the
// whole reason, never an empty file, which would read as a stop without one.
func TestRule20ResidentStopFileIsWhole(t *testing.T) {
	const why = "a cold test run started"
	dir := t.TempDir()
	file := filepath.Join(dir, "stop")
	quit, seen := make(chan struct{}), make(chan string, 1)
	go func() {
		defer close(seen)
		for {
			if b, err := os.ReadFile(file); err == nil && string(b) != why {
				seen <- string(b)
				return
			}
			select {
			case <-quit:
				return
			default:
			}
		}
	}()
	for range 1000 {
		if err := askResidentStop(dir, why); err != nil {
			t.Fatal(err)
		}
		for os.Remove(file) != nil { // Windows: the reader has it open
		}
	}
	close(quit)
	if got, bad := <-seen; bad {
		t.Fatalf("the stop file read %q, want %q", got, why)
	}
}

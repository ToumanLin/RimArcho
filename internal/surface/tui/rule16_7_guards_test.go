package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 16 §7.4: the TUI keeps its own palette (16 §7) for every accent, a custom one included:
// no TUI source reads ui.accent.
func TestRule167TUIIgnoresAccent(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no TUI sources: %v", err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "ui.accent") {
			t.Errorf("16 §7.4: %s reads ui.accent; the TUI keeps the §7 palette for every accent", f)
		}
	}
}

package tui

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRule16TUIKeepsTheLogOffTheScreen: while the TUI draws, a log line (the known-bad list's
// download) goes to <data>/logs/tui.log, never to the terminal; afterwards the log is back
// where it was (16 §9; 1.1.11 VM round V3, Bug 8: the line was written across the screen).
// Run calls it around the program.
func TestRule16TUIKeepsTheLogOffTheScreen(t *testing.T) {
	home := t.TempDir()
	before := log.Writer()
	restore := logAside(home)
	if log.Writer() == os.Stderr || log.Writer() == before {
		t.Error("the log still goes to the terminal")
	}
	log.Print("known-bad list: updated to the signed list")
	restore()
	if log.Writer() != before {
		t.Error("the log was not put back")
	}
	b, err := os.ReadFile(filepath.Join(home, "logs", "tui.log"))
	if err != nil || !strings.Contains(string(b), "known-bad list: updated") {
		t.Errorf("tui.log = %q, %v", b, err)
	}
	src, err := os.ReadFile("model.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "defer logAside(o.App.Home)()\n\tprog := tea.NewProgram(") {
		t.Error("Run does not keep the log aside while the program runs")
	}
}

package cli

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRule16CLIKeepsTheLogOutOfTheOutput: while one command runs, a log line (the known-bad
// list's download, a mirror fallback) goes to <data>/logs/cli.log, never into the command's
// output on the terminal; afterwards the log is back where it was (16 §9; 1.1.11 VM round V1,
// Bug 3: `archo security --update-list` printed "2026/12/10 03:36:52 known-bad list: …" above
// its own lines). runOpened calls it around the command.
func TestRule16CLIKeepsTheLogOutOfTheOutput(t *testing.T) {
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
	b, err := os.ReadFile(filepath.Join(home, "logs", "cli.log"))
	if err != nil || !strings.Contains(string(b), "known-bad list: updated") {
		t.Errorf("cli.log = %q, %v", b, err)
	}
	src, err := os.ReadFile("cli.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "defer logAside(ap.Home)()\n\tctx := context.Background()\n") {
		t.Error("runOpened does not keep the log aside while a command runs")
	}
}

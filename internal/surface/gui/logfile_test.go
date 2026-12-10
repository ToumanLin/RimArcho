//go:build windows || cgo

package gui

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLogToFileWithoutConsole: the window's warnings reach <data>/logs/gui.log also when the
// process has no stderr, as RimArcho.exe started by a double click has none (the 1.1.11 VM
// round found no DevTools warning there: every line had stopped at the dead stderr).
func TestLogToFileWithoutConsole(t *testing.T) {
	home := t.TempDir()
	dead, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	dead.Close() // writes to it fail, like a GUI process's missing stderr
	stderr, out, flags := os.Stderr, log.Writer(), log.Flags()
	os.Stderr = dead
	t.Cleanup(func() { os.Stderr = stderr; log.SetOutput(out); log.SetFlags(flags) })

	f := logToFile(home)
	log.Print("DevTools: a warning")
	log.SetOutput(io.Discard)
	f.Close() // lets go of gui.log before the folder goes
	b, err := os.ReadFile(filepath.Join(home, "logs", "gui.log"))
	if err != nil || !strings.Contains(string(b), "DevTools: a warning") {
		t.Errorf("gui.log = %q, %v; want the warning", b, err)
	}
}

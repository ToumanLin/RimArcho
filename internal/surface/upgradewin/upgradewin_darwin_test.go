package upgradewin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeOsascript replaces osascript with a shell script that logs its last two arguments
// (the title and text after the script) and then its input.
func fakeOsascript(t *testing.T) string {
	dir := t.TempDir()
	log := filepath.Join(dir, "osascript.log")
	script := "#!/bin/sh\nfor a; do last2=\"$prev|$a\"; prev=\"$a\"; done\necho \"$1 $2 $3 $last2\" >> \"" + log + "\"\n/bin/cat >> \"" + log + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, "osascript"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	old := osascript
	osascript = filepath.Join(dir, "osascript")
	t.Cleanup(func() { osascript = old })
	return log
}

// TestMacProgressAndError: on macOS the progress window and the error box are osascript
// running RimArcho's own AppKit scripts (16 §8.1) with the title and text as arguments; the
// progress window reads zenity's protocol ("# text", percent below 100, then 100 to close).
func TestMacProgressAndError(t *testing.T) {
	log := fakeOsascript(t)
	w := Open("RimArcho", "Upgrading")
	if w == nil {
		t.Fatal("no window")
	}
	// Close kills a dialog that has not exited 2 s after it; wait until the fake has started,
	// so a slow start under a loaded test run is not cut short
	for start := time.Now(); time.Since(start) < 20*time.Second; time.Sleep(20 * time.Millisecond) {
		if b, _ := os.ReadFile(log); strings.Contains(string(b), "RimArcho|Upgrading\n") {
			break
		}
	}
	w.Update("Upgrading 50%", 0.5)
	w.Update("Upgrading 100%", 1)
	w.Close()
	w.Close()
	ShowError("RimArcho", "could not open: x")
	b, _ := os.ReadFile(log)
	got := string(b)
	for _, want := range []string{"-l JavaScript -e RimArcho|Upgrading\n", "# Upgrading 50%\n50\n# Upgrading 100%\n99\n100\n", "RimArcho|could not open: x\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	for name, script := range map[string]string{"progress": macProgress, "error": macError} {
		if !strings.Contains(script, "function run(argv)") || !strings.Contains(script, "function shown(win) {}") {
			t.Errorf("%s script lacks run(argv) or the shown hook", name)
		}
	}
	osascript = filepath.Join(t.TempDir(), "missing")
	if Open("RimArcho", "x") != nil {
		t.Fatal("a window without osascript")
	}
}

//go:build !windows

package startdir

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLeaveDeleted: a program started in a deleted folder goes on from the home folder (Linux
// round 13, finding 8: rimarcho and the AppImage panicked in Wails' init).
func TestLeaveDeleted(t *testing.T) {
	home, gone := t.TempDir(), filepath.Join(t.TempDir(), "gone")
	t.Setenv("HOME", home)
	t.Setenv("PWD", "")
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(gone)
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Getwd(); err == nil {
		t.Skip("this system still names a deleted folder") // macOS: nothing to leave, no panic
	}
	leaveDeleted()
	at, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := filepath.EvalSymlinks(home); at != want && at != home {
		t.Fatalf("in %q, want %q", at, home)
	}
}

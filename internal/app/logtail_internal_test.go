package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 11 §2 (VM 2026-12-03 V3 bug 17): SteamCMD rotates console_log.txt at 1 MB into
// console_log.previous.txt. The lines written to the old file since the last read are read
// from there before the new file, so a sign-in logged just before the rotation is seen.
func TestLogTailFollowsRotation(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "console_log.txt")
	if err := os.WriteFile(log, []byte("earlier session\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(log)
	tail := &logTail{path: log, off: st.Size()}
	appendTo := func(p, s string) {
		t.Helper()
		f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString(s); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	appendTo(log, "Logging in user 'player' to Steam Public...\n")
	if got := tail.lines(); strings.Join(got, "|") != "Logging in user 'player' to Steam Public..." {
		t.Fatalf("first read: %q", got)
	}
	// The sign-in goes into the old file, then SteamCMD rotates and goes on in a new one,
	// which grows past the old offset before the next read.
	appendTo(log, "OK\nWaiting for user info...OK\n")
	if err := os.Rename(log, rotatedLog(log)); err != nil {
		t.Fatal(err)
	}
	appendTo(log, strings.Repeat("x", 300)+"\nUnloading Steam API...OK\n")
	got := strings.Join(tail.lines(), "|")
	want := "OK|Waiting for user info...OK|" + strings.Repeat("x", 300) + "|Unloading Steam API...OK"
	if got != want {
		t.Fatalf("after the rotation:\n got %q\nwant %q", got, want)
	}
	// Reads after that continue in the new file only.
	appendTo(log, "done\n")
	if got := tail.lines(); strings.Join(got, "|") != "done" {
		t.Fatalf("after the rotation, next read: %q", got)
	}
	// Review of the V3 fixes: a rotation by copy and truncate keeps the same file, shorter;
	// the rest is read from the copy.
	appendTo(log, "before the copy\n")
	cur, _ := os.ReadFile(log)
	if err := os.WriteFile(rotatedLog(log), cur, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(log, 0); err != nil {
		t.Fatal(err)
	}
	appendTo(log, "after\n")
	if got := strings.Join(tail.lines(), "|"); got != "before the copy|after" {
		t.Fatalf("copy and truncate: %q", got)
	}
	// A new, smaller log without a rotated file (deleted): read from the start. Smaller than
	// the 6 bytes read ("after\n"): Linux may give the new file the old one's inode, and then
	// only the size tells (a same-size new log was once seen as nothing new).
	os.Remove(rotatedLog(log))
	os.Remove(log)
	appendTo(log, "new\n")
	if got := tail.lines(); strings.Join(got, "|") != "new" {
		t.Fatalf("a new log: %q", got)
	}
}

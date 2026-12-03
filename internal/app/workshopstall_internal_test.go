package app

import (
	"os"
	"path/filepath"
	"testing"
)

// readTail drops the cut first line: a fragment such as "01:55:11] [AppID 294100] Download
// item 1 result : Access Denied" is not a line of its own.
func TestReadTailDropsCutLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workshop_log.txt")
	head := "[2026-12-01 01:55:11] [AppID 294100] Download item 1 result : Access Denied\n"
	tail := "[2026-12-03 03:15:34] [AppID 294100] Download item 2 result : OK\n"
	if err := os.WriteFile(path, []byte(head+tail), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := string(readTail(path, int64(len(tail)+20))); got != tail {
		t.Fatalf("cut: %q", got)
	}
	if got := string(readTail(path, 1<<20)); got != head+tail {
		t.Fatalf("whole: %q", got)
	}
	if got := readTail(path, 10); len(got) != 0 {
		t.Fatalf("no whole line: %q", got)
	}
	if workshopLogResult.MatchString("01:55:11] [AppID 294100] Download item 1 result : Access Denied") {
		t.Fatal("a fragment without its date matched")
	}
}

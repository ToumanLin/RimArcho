package procfs

import (
	"os"
	"path/filepath"
	"testing"
)

// GroupWritten sums wchar over one process group and skips the others, a process with no
// io file and command names with spaces and parentheses.
func TestGroupWritten(t *testing.T) {
	root := t.TempDir()
	proc := func(pid, stat, io string) {
		dir := filepath.Join(root, pid)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o644)
		if io != "" {
			os.WriteFile(filepath.Join(dir, "io"), []byte(io), 0o644)
		}
	}
	proc("100", "100 (steamcmd.sh) S 1 100 100 0", "rchar: 5\nwchar: 1000\nwrite_bytes: 4096\n")
	proc("101", "101 (steam cmd (x)) S 100 100 100 0", "wchar: 2500\n")
	proc("102", "102 (other) S 1 200 200 0", "wchar: 99999\n")
	proc("103", "103 (gone) S 100 100 100 0", "")
	os.MkdirAll(filepath.Join(root, "self"), 0o755)
	if n, ok := GroupWritten(root, 100); !ok || n != 3500 {
		t.Fatalf("group 100: %d %v", n, ok)
	}
	if _, ok := GroupWritten(root, 300); ok {
		t.Fatal("an empty group read as written")
	}
	if _, ok := GroupWritten(filepath.Join(root, "missing"), 100); ok {
		t.Fatal("a missing root read as written")
	}
}

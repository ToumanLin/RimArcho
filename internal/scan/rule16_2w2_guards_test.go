package scan

import (
	"os"
	"path/filepath"
	"testing"
)

// 16 §2.9 "Data": a copy's size is its scan snapshot's total_size, summed over its files and
// leaving out .git and .rimarcho (and .svn) folders.
func TestRule162W2SizeLeavesOutGitAndRimArcho(t *testing.T) {
	dir := t.TempDir()
	write := func(rel string, n int) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("About/About.xml", 100)
	write("Defs/A.xml", 20)
	write(".git/objects/pack.bin", 5000)
	write(".rimarcho/state.json", 700)
	write(".svn/entries", 300)
	fp, err := Compute(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if fp.TotalSize != 120 || fp.Count != 2 {
		t.Errorf("size %d of %d files, want 120 of 2", fp.TotalSize, fp.Count)
	}
}

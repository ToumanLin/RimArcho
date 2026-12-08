// Package fakesys builds synthetic Linux /sys trees for tests on any system.
package fakesys

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Block writes <sys>/class/block/<disk> with its removable flag ("0" or "1"), and each
// partition as the kernel lays it out: a folder inside the disk's with a partition file,
// and <sys>/class/block/<part> a symbolic link to it.
func Block(t testing.TB, sys, disk, removable string, parts ...string) {
	t.Helper()
	d := filepath.Join(sys, "class", "block", disk)
	write(t, filepath.Join(d, "removable"), removable+"\n")
	for _, p := range parts {
		pd := filepath.Join(d, p)
		write(t, filepath.Join(pd, "partition"), "1\n")
		link := filepath.Join(sys, "class", "block", p)
		if err := os.Symlink(pd, link); err != nil {
			if runtime.GOOS != "windows" {
				t.Fatal(err)
			}
			t.Skipf("symbolic links need Developer Mode on Windows: %v", err)
		}
	}
}

func write(t testing.TB, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Package fakesys builds synthetic Linux /sys trees for tests on any system.
package fakesys

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// Block writes <sys>/class/block/<disk> with its removable flag ("0" or "1"), and each
// partition as the kernel lays it out: a folder inside the disk's with a partition file,
// and <sys>/class/block/<part> a link to it (a junction on Windows).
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
			if out, err := hide.Cmd(exec.Command("cmd", "/c", "mklink", "/J", link, pd)).CombinedOutput(); err != nil {
				t.Fatalf("mklink /J %s %s: %v\n%s", link, pd, err, out)
			}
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

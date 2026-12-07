//go:build windows

package app_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// 07 §5.2: the copy is assembled in <dir>.archo-tmp and renamed, so a copy that fails
// part-way (here a file another program holds open without sharing) leaves nothing in the
// lock library.
func TestRule07PinFailureLeavesNothing(t *testing.T) {
	t.Parallel()
	e, ws := pinFixture(t)
	scanNow(t, e)
	e.WriteFile(filepath.Join(ws, "Defs", "z.xml"), "<Defs/>")
	p, err := syscall.UTF16PtrFromString(filepath.Join(ws, "Defs", "z.xml"))
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(h)
	if out, code := e.Run("pin", refOf(t, e, "Lockable", "")); code == 0 {
		t.Fatalf("pin copied a file it cannot read:\n%s", out)
	}
	des, _ := os.ReadDir(library(e))
	for _, de := range des {
		t.Errorf("left in the lock library: %s", de.Name())
	}
}

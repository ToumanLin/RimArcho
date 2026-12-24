//go:build !windows

package app

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// TestUpdateLockEndsWithItsHolder: releasing the update lock frees it even while a program
// started at that moment still shares its file (a fork before its exec), so the clean-up
// after an update is not skipped as if an install were running (17 §5.1 step 5).
func TestUpdateLockEndsWithItsHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	release, ok := lockUpdate(path)
	if !ok {
		t.Fatal("not locked")
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	want := fi.Sys().(*syscall.Stat_t)
	shared := -1
	for fd := 3; fd < 1024 && shared < 0; fd++ {
		var st syscall.Stat_t
		if syscall.Fstat(fd, &st) == nil && st.Ino == want.Ino && st.Dev == want.Dev {
			if shared, err = syscall.Dup(fd); err != nil {
				t.Fatal(err)
			}
		}
	}
	if shared < 0 {
		t.Fatal("the lock's file is not open")
	}
	defer syscall.Close(shared)
	release()
	again, ok := lockUpdate(path)
	if !ok {
		t.Fatal("still locked after its release")
	}
	again()
}

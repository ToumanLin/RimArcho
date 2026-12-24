//go:build !windows

package app

import (
	"errors"
	"os"
	"strconv"
	"sync"
	"syscall"
	"time"
)

var updateLocks sync.Map

// lockUpdate holds an exclusive flock on the update folder's lock file: a second process,
// or a second install in this one, is refused. The kernel drops the lock when the process
// ends, so a killed install leaves nothing to clear.
func lockUpdate(path string) (func(), bool) {
	if _, busy := updateLocks.LoadOrStore(path, true); busy {
		return nil, false
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		updateLocks.Delete(path)
		return nil, false
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		updateLocks.Delete(path)
		return nil, false
	}
	// Unlocked by name: a program being started at this moment shares the file until its exec,
	// and closing it here alone would leave the lock held.
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close(); updateLocks.Delete(path) }, true
}

// waitExit waits up to limit for process pid to end.
func waitExit(pid string, limit time.Duration) {
	n, err := strconv.Atoi(pid)
	if err != nil || n <= 0 {
		return
	}
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(n, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		time.Sleep(50 * time.Millisecond) // not scheduled: polls for the updated-from process to exit
	}
}

// programWritable: this user may create and rename entries in the program folder,
// which is all replacing the program files takes (renames, 17 §5.1).
func programWritable(dir string) bool {
	return syscall.Access(dir, 2 /* W_OK */) == nil
}

package app

import (
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// lowerPriority lowers this process's scheduling priority (nice 10) and its I/O priority
// (best effort, lowest level). Best effort. On Linux both belong to each thread, and a new
// thread takes its creator's: every thread this process has is lowered, so the threads
// they start later are too. A thread started by one not lowered yet while the list is read
// would keep the normal priority, so the list is read again until a round finds no new
// thread.
func lowerPriority() { setPriorities(10, ioprioClassBE<<13|7) }

// raisePriority undoes lowerPriority as far as the system allows: the I/O priority always,
// the scheduling priority only with a limit that permits it (RLIMIT_NICE; most systems have
// none). It reports whether the process has normal scheduling priority again.
func raisePriority() bool { return setPriorities(0, 0) }

// raiseOther does nothing: the process does what it may by itself.
func raiseOther(int) {}

const ioprioClassBE = 2

// setPriorities gives every thread of this process a nice value and an I/O priority; it
// reports whether all took the nice value.
func setPriorities(nice, ioprio int) bool {
	const ioprioWhoProcess = 1
	done, all := map[int]bool{}, true
	for range 20 {
		fresh := false
		for _, tid := range threadIDs() {
			if done[tid] {
				continue
			}
			done[tid], fresh = true, true
			if err := unix.Setpriority(unix.PRIO_PROCESS, tid, nice); err != nil && err != unix.ESRCH {
				all = false
			}
			unix.Syscall(unix.SYS_IOPRIO_SET, ioprioWhoProcess, uintptr(tid), uintptr(ioprio))
		}
		if !fresh {
			break
		}
	}
	return all
}

// threadIDs lists this process's threads (only itself when /proc cannot be read).
func threadIDs() []int {
	des, err := os.ReadDir("/proc/self/task")
	if err != nil {
		return []int{0}
	}
	var ids []int
	for _, de := range des {
		if id, err := strconv.Atoi(de.Name()); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

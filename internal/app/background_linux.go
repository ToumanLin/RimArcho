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
func lowerPriority() {
	const ioprioWhoProcess, ioprioClassBE = 1, 2
	ioprio := ioprioClassBE<<13 | 7
	done := map[int]bool{}
	for range 20 {
		fresh := false
		for _, tid := range threadIDs() {
			if done[tid] {
				continue
			}
			done[tid], fresh = true, true
			_ = unix.Setpriority(unix.PRIO_PROCESS, tid, 10)
			unix.Syscall(unix.SYS_IOPRIO_SET, ioprioWhoProcess, uintptr(tid), uintptr(ioprio))
		}
		if !fresh {
			return
		}
	}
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

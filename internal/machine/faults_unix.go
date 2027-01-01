//go:build !windows

package machine

import "syscall"

func pageFaults() (Faults, bool) {
	var u syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &u) != nil {
		return Faults{}, false
	}
	return Faults{All: int64(u.Minflt) + int64(u.Majflt), Hard: int64(u.Majflt)}, true
}

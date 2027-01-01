//go:build !windows && !linux

package app

import "syscall"

// lowerPriority lowers this process's scheduling priority (nice 10). Best effort.
func lowerPriority() { _ = syscall.Setpriority(syscall.PRIO_PROCESS, 0, 10) }

// raisePriority undoes lowerPriority, which the system allows only some users; it reports
// whether it did.
func raisePriority() bool { return syscall.Setpriority(syscall.PRIO_PROCESS, 0, 0) == nil }

// raiseOther does nothing: the process does what it may by itself.
func raiseOther(int) {}

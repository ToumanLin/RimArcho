package store

// ProcessAlive reports whether a process with this ID is running (a resident session's
// supervisor or owner, 20 §2).
func ProcessAlive(pid int) bool { return pid > 0 && processAlive(pid) }

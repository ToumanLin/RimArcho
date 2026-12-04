package app

import "runtime"

// Background work is work the player did not start: the window's rescans after the Mod
// folders changed (04 §1.6) and its automatic checks (16 §8.9). It runs in a child process
// that SetBackground lowers, so it never makes the computer feel slow (16 §10).

// BackgroundWorkers is how many threads background work uses on a computer with threads
// logical processors: two while a game runs, else a quarter of them, at least two and at
// most four, and never more than half of them, so one or more stay free for the desktop.
func BackgroundWorkers(threads int, gameRunning bool) int {
	n := max(2, min(4, threads/4))
	if gameRunning {
		n = 2
	}
	return max(1, min(n, threads/2))
}

// SetBackground makes this process background work: below normal priority with EcoQoS on
// Windows (nice 10 and the lowest best-effort I/O priority on Linux, lowerPriority), at
// most BackgroundWorkers threads for Go. A scan then also reads at most that many Mod
// folders at once (ScanWith). It returns the threads and whether a RimWorld process runs.
//
// Windows' background processing mode (PROCESS_MODE_BACKGROUND_BEGIN) is not used: it
// also lowers the memory priority, and a scan in it took about twice the CPU time (18).
func (a *App) SetBackground() (threads int, gameRunning bool) {
	lowerPriority()
	gameRunning = a.anyGameRunning()
	threads = BackgroundWorkers(runtime.NumCPU(), gameRunning)
	runtime.GOMAXPROCS(threads)
	a.Background = threads
	return threads, gameRunning
}

package machine

import "time"

// ProcessCPU is the CPU time, user and system, all threads, this process has used so far;
// ok is false when the system does not say. It can be as coarse as 16 ms on Windows.
func ProcessCPU() (cpu time.Duration, ok bool) { return processCPU() }

// Slept is how long the computer has slept since it started (sleep, hibernation, suspend):
// a clock that runs while it sleeps, less one that stops. Only the difference of two calls
// means anything: each is up to sleptBracket too small (below 0 on a computer that never
// slept), so a difference is off by less than that. ok is false when the system lacks one of the clocks or they could not be
// read close enough together. What Windows does in Modern Standby (S0 low power idle) is
// not documented: such sleep may not count (17 §7.4).
func Slept() (time.Duration, bool) { return slept(sleepClocks) }

// sleptBracket is how close together slept reads the clocks: a thread that loses the
// processor between the two reads would otherwise look like sleep.
const sleptBracket = time.Millisecond

// slept reads running (runs while the computer sleeps) before and after awake (stops) and
// takes the first pair of reads close enough together.
func slept(clocks func() (running, awake func() time.Duration, ok bool)) (time.Duration, bool) {
	running, awake, ok := clocks()
	if !ok {
		return 0, false
	}
	for range 10 {
		before, a, after := running(), awake(), running()
		if d := after - before; d >= 0 && d < sleptBracket {
			return before - a, true
		}
	}
	return 0, false
}

package machine

import (
	"time"

	"golang.org/x/sys/unix"
)

// sleepClocks: on macOS CLOCK_MONOTONIC keeps counting while the computer sleeps and
// CLOCK_UPTIME_RAW stops (clock_gettime(3)).
func sleepClocks() (running, awake func() time.Duration, ok bool) {
	read := func(clock int32) (time.Duration, bool) {
		var t unix.Timespec
		err := unix.ClockGettime(clock, &t)
		return time.Duration(t.Nano()), err == nil
	}
	if _, ok := read(unix.CLOCK_MONOTONIC); !ok {
		return nil, nil, false
	}
	if _, ok := read(unix.CLOCK_UPTIME_RAW); !ok {
		return nil, nil, false
	}
	of := func(clock int32) func() time.Duration {
		return func() time.Duration { d, _ := read(clock); return d }
	}
	return of(unix.CLOCK_MONOTONIC), of(unix.CLOCK_UPTIME_RAW), true
}

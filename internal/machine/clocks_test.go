package machine

import (
	"runtime"
	"testing"
	"time"
)

func TestSlept(t *testing.T) {
	var reads []time.Duration // what the running clock says, in order
	awake := time.Minute
	clocks := func() (func() time.Duration, func() time.Duration, bool) {
		return func() time.Duration { r := reads[0]; reads = reads[1:]; return r },
			func() time.Duration { return awake }, true
	}
	reads = []time.Duration{time.Hour, time.Hour}
	if d, ok := slept(clocks); !ok || d != 59*time.Minute {
		t.Errorf("slept %v, %v", d, ok)
	}
	// never slept: the awake clock is read a moment later, so it is ahead
	awake, reads = time.Hour+230*time.Nanosecond, []time.Duration{time.Hour, time.Hour + 500*time.Nanosecond}
	if d, ok := slept(clocks); !ok || d != -230*time.Nanosecond {
		t.Errorf("never slept: %v, %v", d, ok)
	}
	awake = time.Minute
	// a first pair of reads far apart (this thread lost the processor) is read again
	reads = []time.Duration{time.Hour, time.Hour + time.Second, time.Hour + 2*time.Second, time.Hour + 2*time.Second}
	if d, ok := slept(clocks); !ok || d != 59*time.Minute+2*time.Second {
		t.Errorf("after a slow pair: %v, %v", d, ok)
	}
	reads = nil
	for i := range 20 {
		reads = append(reads, time.Duration(i)*time.Second)
	}
	if d, ok := slept(clocks); ok {
		t.Errorf("never close enough together: %v is known", d)
	}
	if _, ok := slept(func() (func() time.Duration, func() time.Duration, bool) { return nil, nil, false }); ok {
		t.Error("known without the clocks")
	}
}

// The real clocks: read only, the computer stays awake.
func TestRealClocks(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("no sleep clocks here")
	}
	a, ok := Slept()
	b, ok2 := Slept()
	// Only a difference means anything. On macOS the two clocks need not start together
	// (CI's macos-15 runner: both reads -531 ms), so a reading itself may be below 0 there.
	early := a <= -sleptBracket && runtime.GOOS != "darwin"
	if d := b - a; !ok || !ok2 || early || d <= -sleptBracket || d >= sleptBracket {
		t.Errorf("slept %v (%v), then %v (%v)", a, ok, b, ok2)
	}
	cpu, ok := ProcessCPU()
	for until := time.Now().Add(10 * time.Second); ok && time.Now().Before(until); {
		if later, _ := ProcessCPU(); later > cpu {
			if later-cpu > time.Minute {
				t.Errorf("%v of CPU time in a moment", later-cpu)
			}
			return
		}
	}
	t.Errorf("the CPU time (%v, %v) does not grow", cpu, ok)
}

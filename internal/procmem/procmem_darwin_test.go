package procmem

import (
	"os"
	"testing"
)

// proc_pid_rusage through the proc_info system call: this process's memory is known and
// consistent; a process that does not exist is not.
func TestMacProcessMemory(t *testing.T) {
	u, ok := Of(os.Getpid())
	if !ok || u.Resident < 1<<20 || u.Footprint < 1<<20 || u.PeakFootprint < u.Footprint || u.Resident > 1<<40 {
		t.Fatalf("usage %+v %v", u, ok)
	}
	ws, private, peak := MB()
	if ws <= 0 || private <= 0 || peak < private {
		t.Fatalf("MB %v %v %v", ws, private, peak)
	}
	if _, ok := Of(1 << 30); ok {
		t.Fatal("a missing process has memory")
	}
}

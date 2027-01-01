package machine

import (
	"os"
	"testing"
)

// Memory touched for the first time is a fault, and a hard fault is one of them.
func TestPageFaults(t *testing.T) {
	a, ok := PageFaults()
	if !ok || a.All <= 0 || a.Hard < 0 || a.Hard > a.All {
		t.Fatalf("faults %+v, %v", a, ok)
	}
	b := make([]byte, 64<<20)
	for i := 0; i < len(b); i += os.Getpagesize() {
		b[i] = 1
	}
	// large pages (Linux) can take 64 MB in 32 faults
	if c, ok := PageFaults(); !ok || c.All < a.All+32 || c.Hard < a.Hard {
		t.Errorf("faults %+v, then %+v, %v", a, c, ok)
	}
}

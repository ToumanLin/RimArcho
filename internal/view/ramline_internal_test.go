package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRAMLineNamesTheSystemsTerm: Can it run's RAM line names the working set in the system's
// own terms (Task Manager on Windows, Activity Monitor on macOS, resident memory (RSS) on
// Linux), and only where the system did not report its memory does it say so instead (16 §2.4).
func TestRAMLineNamesTheSystemsTerm(t *testing.T) {
	var c app.MemoryAssessment
	c.Hardware.TotalRAM = 8 << 30
	for goos, want := range map[string]string{"windows": "Task Manager", "darwin": "Activity Monitor", "linux": "RSS"} {
		if got := ramLine(goos, c, "1.2 GB", "6.2 GB", "7.8 GB"); !strings.Contains(got, want) || !strings.Contains(got, "6.2 GB") {
			t.Errorf("%s: %q, want %q and the available memory", goos, got, want)
		}
	}
	c.Hardware.RAMAvailableUnknown = true
	if got := ramLine("linux", c, "1.2 GB", "6.2 GB", "7.8 GB"); !strings.Contains(got, "available memory unknown") {
		t.Errorf("linux, available unknown: %q", got)
	}
	c.Hardware.TotalRAM = 0
	if got := ramLine("darwin", c, "1.2 GB", "", ""); !strings.Contains(got, "available and total memory unknown") {
		t.Errorf("darwin, nothing known: %q", got)
	}
}

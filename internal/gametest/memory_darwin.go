package gametest

import (
	"os/exec"

	"github.com/ToumanLin/RimArcho/internal/procmem"
)

// peakMemoryMB is the game's peak physical footprint (macOS has no working set; the
// footprint is what Activity Monitor shows as its Memory).
func peakMemoryMB(pid int) int64 {
	u, ok := procmem.Of(pid)
	if !ok {
		return 0
	}
	return u.PeakFootprint / (1 << 20)
}

func detach(*exec.Cmd) {}

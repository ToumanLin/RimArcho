package analyze

import (
	"fmt"
	"os"
	"time"
)

// setBenchReaders sets Input.Readers for TestDefPhaseScale (0: the default), and with
// RIMARCHO_DEFS_LATER=1 InactiveLater, as a check does.
func setBenchReaders(in *Input, n int) {
	in.Readers = n
	in.InactiveLater = os.Getenv("RIMARCHO_DEFS_LATER") != ""
}

// benchFinish waits for the disabled Mods' facts after Run returned (InactiveLater) and
// says how long Run took to return and how long the disabled Mods' steps took beside it.
func benchFinish(out *Output, returned time.Duration) string {
	if out.off == nil || out.off.finished {
		return ""
	}
	w := out.FinishInactive()
	return fmt.Sprintf(" | later: run returned %v, disabled steps %v, then waited %v", returned.Round(time.Millisecond), out.Stats.DefTimes.Inactive.Round(time.Millisecond), w.Round(time.Millisecond))
}

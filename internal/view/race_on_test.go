//go:build race

package view_test

import "time"

// timingLimit stretches a wall-clock bound under the race detector, which runs
// code several times slower; the bound still catches a lost batch or lock wait.
// 8×, not 4×: on CI's race job the parent-template page (6 ms here, 50 ms target)
// took 204–212 ms against 4×'s 200 ms with no change in the code (2026-12-11);
// the check and linux jobs still hold the plain targets.
func timingLimit(d time.Duration) time.Duration { return 8 * d }

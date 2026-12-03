package analyze

import "time"

// setBenchReaders sets Input.Readers for TestDefPhaseScale (0: the default).
func setBenchReaders(in *Input, n int) { in.Readers = n }

// benchFinish says how long the disabled Mods' steps took beside the later layers.
func benchFinish(out *Output, returned time.Duration) string {
	d := out.Stats.DefTimes
	return " | disabled steps " + d.Inactive.Round(time.Millisecond).String() + ", waited " + d.Waited.Round(time.Millisecond).String()
}

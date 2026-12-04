package app

import "testing"

// 05 §3: the check's memory limit follows the computer's memory; 16 §8.9: an automatic
// check's threads follow the processor and whether a game runs.
func TestAnalyzeLimits(t *testing.T) {
	const gib = int64(1) << 30
	for _, c := range []struct {
		ram  int64
		want int64
	}{
		{0, 512 << 20},                 // unknown
		{4 * gib, 512 << 20},           // 4 GB
		{8*gib - 300<<20, 1 << 30},     // "8 GB" as Windows reports it
		{16 * gib, 1 << 30},            // 16 GB
		{24 * gib, 1 << 30},            // 24 GB
		{32*gib - 400<<20, 1536 << 20}, // "32 GB"
		{64 * gib, 1536 << 20},
	} {
		if got := AnalyzeMemoryLimit(c.ram); got != c.want {
			t.Errorf("AnalyzeMemoryLimit(%d MiB) = %d MiB, want %d", c.ram>>20, got>>20, c.want>>20)
		}
	}
	for _, c := range []struct {
		threads int
		game    bool
		want    int
	}{{1, false, 1}, {2, false, 1}, {3, false, 1}, {4, false, 2}, {8, false, 2}, {12, false, 3}, {16, false, 4}, {32, false, 4}, {32, true, 2}, {2, true, 1}, {4, true, 2}} {
		if got := BackgroundWorkers(c.threads, c.game); got != c.want {
			t.Errorf("BackgroundWorkers(%d, %v) = %d, want %d", c.threads, c.game, got, c.want)
		}
	}
}

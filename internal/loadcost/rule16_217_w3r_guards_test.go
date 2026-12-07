package loadcost

import "testing"

// 16 §2.17: on 1.6 the VRAM beyond UsableVRAM (90 %) of the dedicated capacity spills to
// RAM; without dedicated VRAM all of it does; 1.7 spills nothing.
func TestRule16217SpillBeyondNinetyPercent(t *testing.T) {
	const gib = int64(1) << 30
	if low, high := Spill(Game16, 10*gib, 12*gib, 10*gib); low != gib || high != 3*gib {
		t.Fatalf("1.6, 10 GiB card: spill %d/%d, want %d/%d", low, high, gib, 3*gib)
	}
	if low, high := Spill(Game16, 2*gib, 3*gib, 0); low != 2*gib || high != 3*gib {
		t.Fatalf("1.6, no dedicated VRAM: spill %d/%d", low, high)
	}
	if low, high := Spill(Game17, 20*gib, 20*gib, gib); low != 0 || high != 0 {
		t.Fatalf("1.7 spills %d/%d", low, high)
	}
}

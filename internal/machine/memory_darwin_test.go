package machine

import "testing"

// 16 §2.3 on macOS: RAM from hw.memsize, available memory from kern.memorystatus_level,
// and on Apple silicon the GPU's share of the unified memory as its "video memory".
func TestMacMemory(t *testing.T) {
	m := Read()
	if m.Error != "" || m.TotalRAM <= 0 || m.TotalRAM != TotalRAM() {
		t.Fatalf("memory %+v", m)
	}
	if m.RAMAvailableUnknown || m.AvailableRAM <= 0 || m.AvailableRAM > m.TotalRAM {
		t.Fatalf("available %d of %d", m.AvailableRAM, m.TotalRAM)
	}
	if len(m.Adapters) == 1 && (m.VRAM() <= 0 || m.VRAM() >= m.TotalRAM) {
		t.Fatalf("unified GPU memory %+v", m.Adapters)
	}
}

func TestUnifiedGPUMemory(t *testing.T) {
	const gib = int64(1) << 30
	if got := unifiedGPUMemory(16*gib, 0); got != 16*gib/100*74 {
		t.Errorf("16 GB estimate %d", got)
	}
	if got := unifiedGPUMemory(16*gib, 12000); got != 12000<<20 {
		t.Errorf("wired limit set: %d", got)
	}
	if got := unifiedGPUMemory(16*gib, 1<<20); got != 16*gib {
		t.Errorf("limit above RAM: %d", got)
	}
}

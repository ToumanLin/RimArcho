package machine

import (
	"testing"
	"time"
)

// 16 §2.4 "Memory": the probe never blocks a page: Cached returns the snapshot it has and
// reads in the background; a snapshot younger than 30 seconds is reused without a new read.
// Not parallel: it uses the package's one cache.
func TestRule1624ProbeCachedAndNonBlocking(t *testing.T) {
	cache.Lock()
	cache.value, cache.checked, cache.refreshing = Memory{TotalRAM: 7}, time.Now(), false
	cache.Unlock()
	if m := Cached(); m.TotalRAM != 7 {
		t.Fatalf("a fresh snapshot was not reused: %+v", m)
	}
	cache.Lock()
	refreshing := cache.refreshing
	cache.Unlock()
	if refreshing {
		t.Fatal("a snapshot under 30 s old started a new read")
	}
	cache.Lock()
	cache.checked = time.Now().Add(-31 * time.Second)
	cache.Unlock()
	start := time.Now()
	if m := Cached(); m.TotalRAM != 7 {
		t.Fatalf("an old snapshot is still returned while the new read runs: %+v", m)
	}
	if time.Since(start) > 50*time.Millisecond {
		t.Fatal("Cached waited for the probe")
	}
	cache.Lock()
	done := cache.done
	cache.Unlock()
	<-done
}

// 16 §2.4 "Memory": VRAM is the first adapter's dedicated memory in the system's
// high-performance order, never the sum of several cards; a dedicated size under
// MinDedicatedVRAM (shared system memory, a token figure) is unknown.
func TestRule1624VRAMFirstAdapterNotSummed(t *testing.T) {
	m := Memory{Adapters: []Adapter{{Name: "fast", Dedicated: 8 << 30}, {Name: "other", Dedicated: 12 << 30}}}
	if m.VRAM() != 8<<30 {
		t.Fatalf("VRAM %d: not the first adapter alone", m.VRAM())
	}
	if (Memory{Adapters: []Adapter{{Name: "igpu", Dedicated: 128 << 20}}}).VRAM() != 0 {
		t.Fatal("an integrated GPU's token figure counted as dedicated VRAM")
	}
	if (Memory{}).VRAM() != 0 {
		t.Fatal("no adapter is not unknown")
	}
}

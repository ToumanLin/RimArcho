// Package machine reads the machine RimArcho runs on without scanning game or mod files:
// hardware capacity, Wine, and the console.
package machine

import (
	"sync"
	"time"
)

type Adapter struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name"`
	Dedicated int64  `json:"dedicated"`
}

type Memory struct {
	TotalRAM        int64     `json:"totalRAM"`
	AvailableRAM    int64     `json:"availableRAM"`
	CommitAvailable int64     `json:"commitAvailable"`
	// PagefileGrowth: how much the commit limit can still rise because a page file may grow
	// (Windows; GitHub #96): CommitAvailable counts the page files at their current size.
	PagefileGrowth int64 `json:"pagefileGrowth,omitempty"`
	Adapters        []Adapter `json:"adapters,omitempty"`
	SampledAt       time.Time `json:"sampledAt"`
	// RAMAvailableUnknown distinguishes an absent Linux counter from measured zero.
	RAMAvailableUnknown bool   `json:"ramAvailableUnknown,omitempty"`
	Error               string `json:"error,omitempty"`
}

// MinDedicatedVRAM is the smallest dedicated size taken as a graphics card's own
// memory (16 §2.4). Below it the adapter keeps its textures in shared system memory
// or reports a token figure: VMware's SVGA adapter reports 4 MB and Intel integrated
// graphics about 128 MB. Capping 1.7 textures (loadcost.Cap17) or sizing 1.6's spill
// on such a figure would understate RAM, so it counts as unknown instead.
const MinDedicatedVRAM = 1 << 30

// VRAM uses Windows' high-performance adapter ordering. This is a candidate,
// not proof of the adapter selected by the game's renderer or per-app overrides.
// 0 (unknown) when no adapter was read or its dedicated memory is below MinDedicatedVRAM.
func (m Memory) VRAM() int64 {
	if len(m.Adapters) == 0 || m.Adapters[0].Dedicated < MinDedicatedVRAM {
		return 0
	}
	return m.Adapters[0].Dedicated
}

var cache struct {
	sync.Mutex
	value      Memory
	refreshing bool
	done       chan struct{}
	checked    time.Time
}

// Cached never waits for a native probe. The first call starts one background read;
// further reads reuse the snapshot for 30 seconds, including failed probes.
func Cached() Memory {
	cache.Lock()
	defer cache.Unlock()
	if !cache.refreshing && time.Since(cache.checked) >= 30*time.Second {
		cache.refreshing = true
		cache.done = make(chan struct{})
		go func() {
			m := Read()
			cache.Lock()
			cache.value = m
			cache.checked = time.Now()
			cache.refreshing = false
			close(cache.done)
			cache.Unlock()
		}()
	}
	return cache.value
}

// Measure refreshes a missing snapshot in a caller that already runs off the page path.
func Measure() Memory {
	m := Cached()
	if !m.SampledAt.IsZero() {
		return m
	}
	cache.Lock()
	done := cache.done
	cache.Unlock()
	if done != nil {
		<-done
	}
	cache.Lock()
	defer cache.Unlock()
	return cache.value
}

// Pagefile is one page file as configured and as it is now (Windows).
type Pagefile struct {
	Current int64 // its size now
	// Max: the largest size configured; 0 when Windows manages its size
	Max                    int64
	VolumeSize, VolumeFree int64 // the volume it lives on
}

// pagefileMargin is the free space a growing page file is taken to leave on its volume.
const pagefileMargin = 2 << 30

// PagefileGrowth is how much the page files can still grow (GitHub #96): for each, the room
// up to its maximum, at most its volume's free space less pagefileMargin. A system-managed
// page file grows to 3 × RAM or 4 GB, whichever is larger, at most an eighth of its volume
// (Windows' documented limit); one with a set maximum, to that maximum.
func PagefileGrowth(files []Pagefile, totalRAM int64) int64 {
	var out int64
	for _, f := range files {
		top := f.Max
		if top == 0 {
			top = max(3*totalRAM, 4<<30)
			if f.VolumeSize > 0 {
				top = min(top, f.VolumeSize/8)
			}
		}
		room := min(top-f.Current, f.VolumeFree-pagefileMargin)
		if room > 0 {
			out += room
		}
	}
	return out
}

package machine

import (
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Read is RAM from sysctl and, on Apple silicon, the GPU's share of the unified memory.
//
// Available RAM is kern.memorystatus_level, the share of memory the kernel counts as free
// before memory pressure (memory_pressure(1)'s "System-wide memory free percentage"): free,
// file cache, purgeable and compressible pages, what Linux's MemAvailable means. macOS
// grows its swap as needed and has no commit limit, so CommitAvailable stays 0 and
// Can it run compares with available RAM (CommitBudget), as on Linux.
func Read() Memory {
	m := Memory{SampledAt: time.Now(), RAMAvailableUnknown: true}
	total := TotalRAM()
	if total <= 0 {
		m.Error = "cannot read hw.memsize"
		return m
	}
	m.TotalRAM = total
	if level, err := unix.SysctlUint32("kern.memorystatus_level"); err == nil && level <= 100 {
		m.AvailableRAM = total / 100 * int64(level)
		m.RAMAvailableUnknown = false
	}
	if arm, err := unix.SysctlUint32("hw.optional.arm64"); err == nil && arm == 1 {
		name, _ := unix.Sysctl("machdep.cpu.brand_string") // "Apple M4": the GPU is the chip's
		wired, _ := unix.SysctlUint32("iogpu.wired_limit_mb")
		m.Adapters = []Adapter{{Name: strings.TrimSpace(name), Dedicated: unifiedGPUMemory(total, int64(wired))}}
	}
	return m
}

// TotalRAM is the computer's physical memory in bytes (0: unknown).
func TotalRAM() int64 {
	v, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return 0
	}
	return int64(v)
}

// unifiedGPUMemory is how much of an Apple silicon Mac's memory the GPU may use: Metal's
// recommendedMaxWorkingSetSize, which needs Objective-C (cgo) to read. It is estimated as
// 74% of RAM, measured on the 16 GB M4 (macOS 26, 2026-12-08: 12,713,115,648 of
// 17,179,869,184 bytes), unless the user set iogpu.wired_limit_mb, which replaces it.
// The GPU's memory is not separate from RAM: textures held there count in the game's
// footprint too.
func unifiedGPUMemory(total, wiredLimitMB int64) int64 {
	if wiredLimitMB > 0 {
		return min(wiredLimitMB<<20, total)
	}
	return total / 100 * 74
}

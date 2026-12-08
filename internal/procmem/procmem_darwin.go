package procmem

import (
	"encoding/binary"
	"os"
	"syscall"
	"unsafe"
)

// macOS has no /proc and RimArcho builds without cgo: proc_pid_rusage is libproc's
// proc_info system call (SYS_PROC_INFO, PROC_INFO_CALL_PIDRUSAGE) with flavor
// RUSAGE_INFO_V4, whose struct rusage_info_v4 (<sys/resource.h>) is a 16-byte UUID and
// 35 64-bit counters.
const (
	sysProcInfo        = 336 // SYS_PROC_INFO
	procInfoPidRusage  = 9   // PROC_INFO_CALL_PIDRUSAGE
	rusageInfoV4       = 4
	rusageV4Size       = 16 + 35*8
	offResident        = 64  // ri_resident_size
	offFootprint       = 72  // ri_phys_footprint
	offLifetimeMaxFoot = 240 // ri_lifetime_max_phys_footprint
)

// Usage is one process's memory in bytes: resident, its physical footprint (what Activity
// Monitor calls Memory: private, compressed and GPU memory included) and the footprint's
// peak over the process's life.
type Usage struct{ Resident, Footprint, PeakFootprint int64 }

// Of reads process pid's memory; ok is false when it is gone or not this user's.
func Of(pid int) (u Usage, ok bool) {
	var buf [rusageV4Size]byte
	_, _, errno := syscall.Syscall6(sysProcInfo, procInfoPidRusage, uintptr(pid), rusageInfoV4, 0, uintptr(unsafe.Pointer(&buf[0])), 0)
	if errno != 0 {
		return Usage{}, false
	}
	at := func(off int) int64 { return int64(binary.LittleEndian.Uint64(buf[off:])) }
	return Usage{Resident: at(offResident), Footprint: at(offFootprint), PeakFootprint: at(offLifetimeMaxFoot)}, true
}

// MB returns resident memory, the physical footprint (macOS's private-bytes counterpart)
// and the footprint's peak in MiB.
func MB() (ws, private, peak float64) {
	u, ok := Of(os.Getpid())
	if !ok {
		return 0, 0, 0
	}
	return float64(u.Resident) / (1 << 20), float64(u.Footprint) / (1 << 20), float64(u.PeakFootprint) / (1 << 20)
}

package machine

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// pageFaults reads the system's process list: GetProcessMemoryInfo counts all faults
// together, and only the list has the hard ones (Windows 7 and later). Both are 32-bit
// counters.
func pageFaults() (Faults, bool) {
	const header = unsafe.Sizeof(windows.SYSTEM_PROCESS_INFORMATION{})
	self := uintptr(windows.GetCurrentProcessId())
	size := uint32(1 << 20)
	for range 5 {
		buf := make([]uint64, (size+7)/8) // aligned as the structure is
		size = uint32(len(buf) * 8)
		base := unsafe.Pointer(&buf[0])
		var used uint32
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, base, size, &used)
		if err == windows.STATUS_INFO_LENGTH_MISMATCH {
			size = max(2*size, used+used/4) // processes start meanwhile
			continue
		}
		if err != nil || used > size {
			return Faults{}, false
		}
		for at := uintptr(0); at+header <= uintptr(used); {
			p := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Add(base, at))
			if p.UniqueProcessID == self {
				return Faults{All: int64(p.PageFaultCount), Hard: int64(p.HardFaultCount)}, true
			}
			if p.NextEntryOffset == 0 {
				break
			}
			at += uintptr(p.NextEntryOffset)
		}
		return Faults{}, false
	}
	return Faults{}, false
}

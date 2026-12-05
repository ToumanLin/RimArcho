package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

type ioCounters struct{ ReadOps, WriteOps, OtherOps, ReadBytes, WriteBytes, OtherBytes uint64 }

var (
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	procGetProcessIoCounts = kernel32.NewProc("GetProcessIoCounters")
	ntdll                  = windows.NewLazySystemDLL("ntdll.dll")
	procNtSetSystemInfo    = ntdll.NewProc("NtSetSystemInformation")
)

// readIO is this process's I/O counters (bytes the process asked to read, cache hits
// included; the cold/warm difference shows in time, the disk's own reads in the caller's
// before/after of the drive counters).
func readIO() ioCounters {
	var c ioCounters
	procGetProcessIoCounts.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&c)))
	return c
}

// purgeStandby empties the standby list (MemoryPurgeStandbyList), so the next reads come
// from the disk: what RAMMap's "Empty Standby List" does. Needs SeProfileSingleProcessPrivilege.
func purgeStandby() string {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &tok); err != nil {
		return "token: " + err.Error()
	}
	defer tok.Close()
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr("SeProfileSingleProcessPrivilege"), &luid); err != nil {
		return "privilege: " + err.Error()
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	if err := windows.AdjustTokenPrivileges(tok, false, &tp, 0, nil, nil); err != nil {
		return "adjust: " + err.Error()
	}
	cmd := uint32(4)                                                          // MemoryPurgeStandbyList
	r, _, _ := procNtSetSystemInfo.Call(80, uintptr(unsafe.Pointer(&cmd)), 4) // SystemMemoryListInformation
	if r != 0 {
		return fmt.Sprintf("NtSetSystemInformation 0x%x", r)
	}
	return "ok"
}

package app

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// SystemBasicProcessInformation (Winternl.h, NtQuerySystemInformation).
// Only a negative answer is useful: keep Toolhelp for actual games, older
// Windows, an incomplete table, or any unexpected layout. No cached answers.
const basicProcesses = 252

type basicProcess struct {
	next        uint32
	pid, parent uintptr
	sequence    uint64
	image       windows.NTUnicodeString
}

func noGameInSnapshot() bool {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return false
	}
	buf := make([]byte, 128<<10)
	var used uint32
	if err := windows.NtQuerySystemInformation(basicProcesses, unsafe.Pointer(&buf[0]), uint32(len(buf)), &used); err != nil || used > uint32(len(buf)) {
		return false
	}
	return noGameInTable(buf[:used])
}

func noGameInTable(buf []byte) bool {
	const size = int(unsafe.Sizeof(basicProcess{}))
	named := false
	for len(buf) >= size {
		row := (*basicProcess)(unsafe.Pointer(&buf[0]))
		n := int(row.next)
		if n == 0 {
			n = len(buf)
		} else if n < size || n > len(buf)-size || n%8 != 0 {
			return false
		}
		name := row.image
		if name.Length == 0 {
			if row.pid != 0 {
				return false
			}
		} else {
			offset := uintptr(unsafe.Pointer(name.Buffer)) - uintptr(unsafe.Pointer(&buf[0]))
			// Never dereference a native pointer until its complete UTF-16
			// span is known to be inside this entry.
			if name.Length%2 != 0 || name.Length > name.MaximumLength ||
				offset%2 != 0 || offset < uintptr(size) || offset > uintptr(n) ||
				uintptr(name.Length) > uintptr(n)-offset {
				return false
			}
			if isGameExe(unsafe.Slice((*uint16)(unsafe.Pointer(&buf[offset])), int(name.Length)/2)) {
				return false
			}
			named = true
		}
		if row.next == 0 {
			return named
		}
		buf = buf[n:]
	}
	return false
}

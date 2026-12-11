package feedback

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// platformUnreachable are Winsock's codes for a relay not reached. Go reports them as these
// Errno values, which errors.Is does not match with syscall.ECONNREFUSED and the like
// (Go's Windows constants for those are invented numbers no socket call returns).
var platformUnreachable = []syscall.Errno{
	windows.WSAECONNREFUSED, windows.WSAECONNRESET, windows.WSAECONNABORTED,
	windows.WSAENETUNREACH, windows.WSAEHOSTUNREACH, windows.WSAETIMEDOUT,
}

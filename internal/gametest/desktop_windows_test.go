package gametest

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// currentDesktop names the desktop of the calling thread.
func currentDesktop() string {
	get := windows.NewLazySystemDLL("user32.dll").NewProc("GetThreadDesktop")
	info := windows.NewLazySystemDLL("user32.dll").NewProc("GetUserObjectInformationW")
	desk, _, _ := get.Call(uintptr(windows.GetCurrentThreadId()))
	var name [256]uint16
	var n uint32
	const uoiName = 2
	info.Call(desk, uoiName, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)*2), uintptr(unsafe.Pointer(&n)))
	return windows.UTF16ToString(name[:])
}

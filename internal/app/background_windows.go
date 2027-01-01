package app

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var procSetProcessInformation = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetProcessInformation")

// lowerPriority puts this process below normal priority and asks Windows for EcoQoS (power
// throttling of execution speed): the scheduler favours the game and the window, and on
// laptops the work tends to run on efficiency cores at lower clocks. Best effort.
func lowerPriority() {
	_ = windows.SetPriorityClass(windows.CurrentProcess(), windows.BELOW_NORMAL_PRIORITY_CLASS)
	efficiency(windows.CurrentProcess(), true)
}

// raisePriority undoes lowerPriority; it reports whether the process has normal priority.
func raisePriority() bool { return raiseProcess(windows.CurrentProcess()) }

// raiseOther is raisePriority for another process of this user. Best effort.
func raiseOther(pid int) {
	h, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	raiseProcess(h)
}

func raiseProcess(h windows.Handle) bool {
	efficiency(h, false)
	return windows.SetPriorityClass(h, windows.NORMAL_PRIORITY_CLASS) == nil
}

// efficiency turns a process's EcoQoS on, or leaves the choice to Windows again.
func efficiency(h windows.Handle, on bool) {
	if procSetProcessInformation.Find() != nil {
		return // before Windows 8
	}
	const processPowerThrottling = 4 // PROCESS_INFORMATION_CLASS
	const executionSpeed = 1         // PROCESS_POWER_THROTTLING_EXECUTION_SPEED
	state := struct{ Version, ControlMask, StateMask uint32 }{1, 0, 0}
	if on {
		state.ControlMask, state.StateMask = executionSpeed, executionSpeed
	}
	procSetProcessInformation.Call(uintptr(h), processPowerThrottling, uintptr(unsafe.Pointer(&state)), unsafe.Sizeof(state))
}

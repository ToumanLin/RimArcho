package app

import (
	"os/exec"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	childJobOnce sync.Once
	childJob     windows.Handle
)

// tieChildBeforeStart: on Windows the tie is made once the child runs (tieChild).
func tieChildBeforeStart(*exec.Cmd) {}

// tieChild puts a helper process into this process's job object, which kills it when this
// process ends however it ends (closed, killed, crashed): a helper that starts the game,
// such as the lag analysis, never outlives the window (19 §10). Best effort: without the
// job the window's close still stops it through its task.
func tieChild(pid int) {
	childJobOnce.Do(func() {
		h, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			return
		}
		info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE}}
		if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
			windows.CloseHandle(h)
			return
		}
		childJob = h // open until this process ends, on purpose
	})
	if childJob == 0 {
		return
	}
	if p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid)); err == nil {
		_ = windows.AssignProcessToJobObject(childJob, p)
		windows.CloseHandle(p)
	}
}

package app

import "github.com/ToumanLin/RimArcho/internal/procfs"

// Written is the bytes a hidden run's process group has written so far (/proc/<pid>/io
// wchar of steamcmd.sh and the program it starts), as consoleProcess.Written on Windows. An
// interactive run shares archo's group and reports nothing.
func (p *workshopProcess) Written() (int64, bool) {
	if !p.group || p.Process == nil {
		return 0, false
	}
	return procfs.GroupWritten("/proc", p.Process.Pid)
}

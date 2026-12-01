package app

import (
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// isGameExe: what gameProcesses takes for RimWorld, by its lower-case executable name.
func isGameExe(name string) bool { return strings.HasPrefix(name, "rimworld") }

// gameProcesses lists the running RimWorld processes (09 §4): executable name starting with
// "rimworld", with full path, start time and, when readable, -savedatafolder.
func gameProcesses() []*GameRun { return listProcesses(isGameExe, true) }

// gameSeen is whether gameProcesses finds any, without their command lines; known is false
// when the process table cannot be read, or a process with the game's name cannot be opened
// and no other is found.
func gameSeen() (running, known bool) {
	procs, ok := listProcessesKnown(isGameExe, false)
	return len(procs) > 0, ok || len(procs) > 0
}

// listProcesses lists the processes whose lower-case executable name matches, with full
// path, start time and, with cmdline, -savedatafolder.
func listProcesses(match func(name string) bool, cmdline bool) []*GameRun {
	out, _ := listProcessesKnown(match, cmdline)
	return out
}

// listProcessesKnown is listProcesses; complete is false when a matching process may be missing.
func listProcessesKnown(match func(name string) bool, cmdline bool) (out []*GameRun, complete bool) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, false
	}
	defer windows.CloseHandle(snap)
	complete = true
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		name := strings.ToLower(windows.UTF16ToString(pe.ExeFile[:]))
		if !match(name) {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pe.ProcessID)
		if err != nil {
			complete = false
			continue
		}
		buf := make([]uint16, windows.MAX_LONG_PATH)
		n := uint32(len(buf))
		var exe string
		if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
			exe = windows.UTF16ToString(buf[:n])
		}
		var c, x, k, u windows.Filetime
		started := time.Time{}
		if windows.GetProcessTimes(h, &c, &x, &k, &u) == nil {
			started = time.Unix(0, c.Nanoseconds())
		}
		line, known := "", false
		if cmdline {
			line, known = processCommandLine(h)
		}
		windows.CloseHandle(h)
		if exe == "" {
			complete = false
			continue
		}
		r := &GameRun{PID: int(pe.ProcessID), Exe: exe, Started: started, ArgsKnown: known}
		if known {
			r.SaveData = SaveDataArg(line)
		}
		out = append(out, r)
	}
	return out, complete && err == windows.ERROR_NO_MORE_FILES
}

// processCommandLine reads a process's command line (Windows 8.1 and later allow it with
// PROCESS_QUERY_LIMITED_INFORMATION); ok is false when it cannot be read.
func processCommandLine(h windows.Handle) (string, bool) {
	buf := make([]byte, 4096)
	for i := 0; i < 3; i++ {
		var n uint32
		err := windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), uint32(len(buf)), &n)
		if err == nil {
			us := (*windows.NTUnicodeString)(unsafe.Pointer(&buf[0]))
			if us.Buffer == nil || us.Length == 0 {
				return "", true
			}
			return windows.UTF16ToString(unsafe.Slice(us.Buffer, us.Length/2)), true
		}
		if n <= uint32(len(buf)) {
			return "", false
		}
		buf = make([]byte, n)
	}
	return "", false
}

// steamClientRunning reports whether steam.exe runs (09 §2 "Without Steam").
func steamClientRunning() bool {
	return len(listProcesses(func(name string) bool { return name == "steam.exe" }, false)) > 0
}

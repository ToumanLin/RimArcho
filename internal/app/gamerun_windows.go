package app

import (
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The live poll only needs an ASCII prefix, not a lower-case copy of
// every executable name. Preserve the old Unicode mapping for non-ASCII names.
func isGameExe(name []uint16) bool {
	const prefix = "rimworld"
	if len(name) < len(prefix) {
		return false
	}
	for i := range len(prefix) {
		if name[i] >= 128 {
			return strings.HasPrefix(strings.ToLower(windows.UTF16ToString(name)), prefix)
		}
		if name[i]|0x20 != uint16(prefix[i]) {
			return false
		}
	}
	return true
}

// gameProcesses lists the running RimWorld processes (09 §4): executable name starting with
// "rimworld", with full path, start time and, when readable, -savedatafolder.
func gameProcesses() []*GameRun {
	if noGameInSnapshot() {
		return nil
	}
	// Only a matching name whose path was unavailable can hide a game.
	// Protected processes with unrelated names never enter this count.
	matches := 0
	out, complete := listProcessesKnown(func(name []uint16) bool {
		if !isGameExe(name) {
			return false
		}
		matches++
		return true
	}, true)
	if !complete && len(out) < matches {
		out = append(out, unknownGame)
	}
	return out
}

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
	out, _ := listProcessesKnown(func(name []uint16) bool {
		return match(strings.ToLower(windows.UTF16ToString(name)))
	}, cmdline)
	return out
}

// listProcessesKnown is listProcesses; complete is false when a matching process may be missing.
func listProcessesKnown(match func(name []uint16) bool, cmdline bool) (out []*GameRun, complete bool) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, false
	}
	defer windows.CloseHandle(snap)
	complete = true
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if !match(pe.ExeFile[:]) {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pe.ProcessID)
		if err != nil {
			// one that exited after the snapshot is not a game nobody can check
			complete = complete && processGone(pe.ProcessID)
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
			complete = complete && processGone(pe.ProcessID)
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

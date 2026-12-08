package app

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// On macOS the game is RimWorld.app/Contents/MacOS/RimWorld (1.7) or RimWorldMac.app's
// program (1.6), the Steam client Steam.app's steam_osx (real Mac, 2026-12-08: Steam's
// ipcserver helper outlives the client, so it does not count). Processes come from sysctl
// (procs_darwin.go); other users' arguments are unreadable, as on Windows.

// isMacGameName: what gameProcesses takes for RimWorld, by the program's lower-case name
// (as isGameExe on Windows).
func isMacGameName(name string) bool { return strings.HasPrefix(strings.ToLower(name), "rimworld") }

// gameProcesses lists the running RimWorld processes (09 §4) with program path, start time
// and, when readable, -savedatafolder.
func gameProcesses() []*GameRun {
	out, _ := macGameProcesses()
	return out
}

// gameSeen is whether gameProcesses finds any; known is false when the process table
// cannot be read.
func gameSeen() (running, known bool) {
	out, err := macGameProcesses()
	return len(out) > 0, err == nil || len(out) > 0
}

func macGameProcesses() ([]*GameRun, error) {
	procs, err := darwinProcs()
	if err != nil {
		return nil, err
	}
	var out []*GameRun
	for _, p := range procs {
		// comm holds the program's first 16 bytes; the full path decides.
		if p.zombie || !isMacGameName(p.comm) {
			continue
		}
		exe, args, err := darwinArgs(p.pid)
		if err != nil || !isMacGameName(filepath.Base(exe)) {
			continue
		}
		r := &GameRun{PID: p.pid, Exe: exe, Started: p.started, ArgsKnown: true}
		r.SaveData = saveDataArgv(args)
		out = append(out, r)
	}
	return out, nil
}

// saveDataArgv is the -savedatafolder=<path> argument's path ("" when none).
func saveDataArgv(args []string) string {
	const prefix = "-savedatafolder="
	for _, a := range args {
		if len(a) >= len(prefix) && strings.EqualFold(a[:len(prefix)], prefix) {
			return a[len(prefix):]
		}
	}
	return ""
}

// steamClientRunning reports whether the Steam client runs (09 §2 "Without Steam"):
// a process whose program is steam_osx; unknown counts as running, so a Steam launch stays
// one.
func steamClientRunning() bool {
	procs, err := darwinProcs()
	if err != nil {
		return true
	}
	for _, p := range procs {
		if p.zombie || p.comm != "steam_osx" {
			continue
		}
		if exe, err := darwinExe(p.pid); err != nil || filepath.Base(exe) == "steam_osx" {
			return true // another user's Steam is unreadable: its name decides
		}
	}
	return false
}

// darwinArgs is process pid's program and arguments (argv[0] first) from kern.procargs2.
func darwinArgs(pid int) (exe string, args []string, err error) {
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return "", nil, err
	}
	exe, args, ok := parseProcArgs(b)
	if !ok {
		return "", nil, errors.New("unreadable process arguments")
	}
	return exe, args, nil
}

// parseProcArgs reads kern.procargs2: argc (32-bit, host order), the program path, NUL
// padding, then argc NUL-terminated arguments and the environment.
func parseProcArgs(b []byte) (exe string, args []string, ok bool) {
	if len(b) < 5 {
		return "", nil, false
	}
	argc := int(int32(uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24))
	b = b[4:]
	i := bytes.IndexByte(b, 0)
	if i <= 0 || argc < 0 {
		return "", nil, false
	}
	exe, b = string(b[:i]), b[i:]
	for len(b) > 0 && b[0] == 0 {
		b = b[1:]
	}
	for len(args) < argc && len(b) > 0 {
		j := bytes.IndexByte(b, 0)
		if j < 0 {
			args = append(args, string(b))
			break
		}
		args = append(args, string(b[:j]))
		b = b[j+1:]
	}
	return exe, args, len(args) == argc
}

package procfs

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// GroupWritten sums wchar (the bytes passed to write calls, /proc/<pid>/io) over the
// processes of process group pgid under root (normally /proc): SteamCMD's steamcmd.sh and
// the program it starts, which writes a Workshop item's files as their chunks arrive
// (GitHub #75). ok is false when no process of the group can be read. A process that ended
// no longer counts, so the sum can fall; callers keep the highest reading.
func GroupWritten(root string, pgid int) (int64, bool) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, false
	}
	var sum int64
	ok := false
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join(root, e.Name(), "stat"))
		if err != nil || statGroup(string(stat)) != pgid {
			continue
		}
		io, err := os.ReadFile(filepath.Join(root, e.Name(), "io"))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(io), "\n") {
			if v, found := strings.CutPrefix(line, "wchar:"); found {
				if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && n >= 0 {
					sum, ok = sum+n, true
				}
			}
		}
	}
	return sum, ok
}

// statGroup is the process group of a /proc/<pid>/stat line, -1 when it cannot be read. The
// command name in parentheses may hold spaces and parentheses itself; the fields after the
// last ")" are state, ppid and pgrp.
func statGroup(stat string) int {
	i := strings.LastIndexByte(stat, ')')
	if i < 0 {
		return -1
	}
	f := strings.Fields(stat[i+1:])
	if len(f) < 3 {
		return -1
	}
	n, err := strconv.Atoi(f[2])
	if err != nil {
		return -1
	}
	return n
}

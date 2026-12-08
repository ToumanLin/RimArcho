//go:build linux || darwin

package app

import (
	"errors"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// Reading SteamCMD's terminal and typing a password or Steam Guard code into it on Linux and macOS
// (steampty_unix.go). The secret goes from the SteamSecret to the terminal's input and is
// cleared; it is never echoed, so the output, log and screen never hold it.

func ptyConsoleOf(pid uint32) *ptyConsole {
	ptys.Lock()
	defer ptys.Unlock()
	return ptys.byPid[pid]
}

// steamConsoleRead returns the rows of SteamCMD's terminal up to its cursor row. A run with no
// terminal of RimArcho's (hidden, or the caller's own) has none: errOwnConsole.
func steamConsoleRead(pid uint32, _ bool) ([]string, int, error) {
	c := ptyConsoleOf(pid)
	if c == nil {
		return nil, 0, errOwnConsole
	}
	lines, y := c.screen()
	return lines, y, nil
}

// steamConsoleType writes s and Enter to SteamCMD's terminal, with echo off.
func steamConsoleType(pid uint32, _ bool, s *SteamSecret) error {
	c := ptyConsoleOf(pid)
	if c == nil {
		return errOwnConsole
	}
	if s.Empty() {
		return errors.New("nothing to type")
	}
	// SteamCMD may have changed its terminal's settings: echo goes off again before typing.
	fd, err := unix.Open(c.slave, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	err = quietTerminal(fd)
	unix.Close(fd)
	if err != nil {
		return err
	}
	b := secretUTF8(s)
	defer clear(b)
	_, err = c.master.Write(b)
	return err
}

// secretUTF8 is s as UTF-8 with a newline (Enter); the caller clears it.
func secretUTF8(s *SteamSecret) []byte {
	b := make([]byte, 0, len(s.b)*3+1)
	for _, r := range utf16.Decode(s.b) {
		b = utf8.AppendRune(b, r)
	}
	return append(b, '\n')
}

// errOwnConsole: the run has no terminal RimArcho reads and types into.
var errOwnConsole = errors.New("no SteamCMD terminal of RimArcho's for this run")

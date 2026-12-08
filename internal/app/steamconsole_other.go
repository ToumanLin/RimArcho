//go:build !windows && !linux && !darwin

package app

import "errors"

// startWorkshopShared: an interactive run already uses the caller's terminal here.
func startWorkshopShared(exe string, args []string, _ bool) (SteamCMDProc, error) {
	return startWorkshopCMD(exe, args, true)
}

// terminalStart: a console run uses the caller's terminal or runs hidden (console_other.go).
func (a *App) terminalStart(start steamStart) steamStart { return start }

// SteamCMD runs in the caller's terminal on other systems (11 §3): the player types there;
// RimArcho does not type into a terminal.
var errOwnConsole = errors.New("no SteamCMD console to type into on this platform")

func steamConsoleRead(uint32, bool) ([]string, int, error) { return nil, 0, errOwnConsole }

func steamConsoleType(uint32, bool, *SteamSecret) error { return errOwnConsole }

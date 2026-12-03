package app

import "golang.org/x/sys/windows"

// startHiddenSteamCMD runs SteamCMD in a console of its own that has no window (11 §3):
// nobody types into it, so a prompt waits instead of reading an empty line, and the run is
// in a job with its children, so ending it (or RimArcho's self-update hand-off) reaches an
// updated SteamCMD it handed over to.
func startHiddenSteamCMD(exe string, args []string) (SteamCMDProc, error) {
	return createSteamProcess(exe, args, windows.CREATE_NO_WINDOW, true)
}

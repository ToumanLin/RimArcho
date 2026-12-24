package view

import (
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// The text of environments and the shared mod folders (03 §2): the environment page, the
// settings page's Mod folders, and the add-environment guide's first step.

// DownloadErrorText is a failed download in the player's words (11 §3): why, then
// SteamCMD's own line.
func DownloadErrorText(err error) string {
	var de *app.DownloadError
	if !errors.As(err, &de) {
		return Humanize(nil, err.Error())
	}
	s := T(de.Why())
	if de.Line != "" {
		s += "  " + Tf("SteamCMD: %s", de.Line)
	}
	return s
}

// BusyError is err in the player's words when another RimArcho process holds the lists: a test
// run or a recording of settings windows, or something that ends in a moment. Any other error
// is returned as it is.
func BusyError(err error) error {
	var busy *app.ErrBusy
	if !errors.As(err, &busy) {
		return err
	}
	if _, ok := busy.TestRun(); ok {
		return errors.New(T("A test run or a recording of settings windows is using the lists. Try again when its game has closed."))
	}
	return errors.New(T("Another RimArcho process is changing a list or starting the game. Try again in a moment."))
}

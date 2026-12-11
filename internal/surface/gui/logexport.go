//go:build windows || cgo

package gui

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// ExportLogText writes the log text of the game log entries the player selected (16 §2.10,
// issue #66) to a .txt file picked in the save dialog, named after the log (name) by
// default. entries is how many there are, for the sentence. "" when the dialog was
// cancelled; there is no dialog outside the window.
func (s *API) ExportLogText(name, text string, entries int) (string, error) {
	if s.x.native == nil {
		return "", errors.New(view.T("no file dialog here; use the desktop window"))
	}
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	if base == "" || base == "." {
		base = "log"
	}
	file, err := s.x.native.saveFile(view.T("export as .txt"), base+"-entries.txt", [][2]string{{"*.txt", "*.txt"}, {"All files (*.*)", "*.*"}})
	if err != nil || file == "" {
		return "", err
	}
	if filepath.Ext(file) == "" {
		file += ".txt"
	}
	if err := app.WriteLogExport(file, text); err != nil {
		return "", err
	}
	return view.Tf("exported %d entries to %s", entries, file), nil
}

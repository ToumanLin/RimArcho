//go:build windows || ((linux || darwin) && cgo)

package cli

import (
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/onewindow"
	"github.com/ToumanLin/RimArcho/internal/surface/gui"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// runGUI opens the GUI. `archo gui` hands over to the GUI program next to it when there is
// one (RimArcho.exe, rimarcho; no console or terminal stays tied to it), else it runs the GUI
// in this process.
func runGUI(ap *app.App, window *onewindow.Window, fromConsole bool) error {
	if fromConsole {
		if sib := guiSibling(); sib != "" {
			view.SetLang(cmds.Setting(ap, "ui.lang"))
			if err := displayPreflight(); err != nil {
				return err
			}
			return handOver(ap, sib)
		}
	}
	// The message box of a window that cannot open is in the install's language (VM
	// 2026-12-06 V3 bug 11: English in a zh install).
	view.SetLang(cmds.Setting(ap, "ui.lang"))
	if err := guiPreflight(); err != nil {
		return err
	}
	return gui.Run(gui.Options{App: ap, Window: window})
}

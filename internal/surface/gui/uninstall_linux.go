//go:build linux && cgo

package gui

import (
	"log"

	"github.com/ToumanLin/RimArcho/internal/inhibit"
	"github.com/ToumanLin/RimArcho/internal/view"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Linux has no window message for a session ending; the block below is asked of the session.
func (s *API) uninstallSessionEnd(_ uintptr, _ uint32, _, _ uintptr) (uintptr, bool) { return 0, false }

// uninstallShutdownBlock asks systemd-logind and the GNOME session not to shut down, sleep
// or log out while an uninstall runs, with the reason Windows shows (16 §8.2). A failed block
// is logged and the uninstall goes on, as on Windows.
func uninstallShutdownBlock(*application.WebviewWindow) func(bool) {
	return inhibit.Toggle(func() (*inhibit.Blocker, error) {
		return inhibit.Session("RimArcho", view.UninstallCloseReason())
	}, func(err error) { log.Printf("uninstall: the session may end during the uninstall: %v", err) })
}

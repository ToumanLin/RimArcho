//go:build cgo

package gui

import (
	"log"

	"github.com/ToumanLin/RimArcho/internal/inhibit"
	"github.com/ToumanLin/RimArcho/internal/view"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// macOS has no window message for a session ending: logging out, restarting and shutting
// down ask the app to quit, and ShouldQuit (allowClose) refuses while an uninstall runs, so
// macOS stops and names RimArcho as the app that cancelled it.
func (s *API) uninstallSessionEnd(_ uintptr, _ uint32, _, _ uintptr) (uintptr, bool) { return 0, false }

// uninstallShutdownBlock holds off idle sleep while an uninstall runs, with the reason Windows
// shows (an IOKit power assertion, listed by `pmset -g assertions`; 16 §8.2). A failed block
// is logged and the uninstall goes on, as on Windows.
func uninstallShutdownBlock(*application.WebviewWindow) func(bool) {
	return inhibit.Toggle(func() (*inhibit.Blocker, error) {
		return inhibit.Session("RimArcho", view.UninstallCloseReason())
	}, func(err error) { log.Printf("uninstall: the Mac may sleep during the uninstall: %v", err) })
}

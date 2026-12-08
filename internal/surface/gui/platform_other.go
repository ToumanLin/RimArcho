//go:build !linux && !darwin && (windows || cgo)

package gui

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// The window needs nothing more on Windows (platform_linux.go and platform_darwin.go have
// the Linux and macOS parts).

func platformApp(*app.App, *application.Options)                       {}
func platformWindow(*app.App, *application.WebviewWindowOptions)       {}
func platformStart(*application.App, *application.WebviewWindow) error { return nil }

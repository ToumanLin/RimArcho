//go:build cgo

package gui

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// The macOS window: WKWebView through Wails. It needs only the drop target.

func platformApp(*app.App, *application.Options) {}

// platformWindow turns on Wails' drag destination; wireNativeDrop takes the files.
func platformWindow(_ *app.App, o *application.WebviewWindowOptions) { o.EnableFileDrop = true }

func platformStart(*application.App, *application.WebviewWindow) error { return nil }

//go:build (windows || cgo) && !darwin

package gui

import "github.com/wailsapp/wails/v3/pkg/application"

// setFrame gives the window its frame: size first, then position, which on Windows and on
// X11 land exactly (on macOS see windowframe_darwin.go).
func setFrame(win *application.WebviewWindow, x, y, w, h int) {
	win.SetSize(w, h)
	win.SetPosition(x, y)
}

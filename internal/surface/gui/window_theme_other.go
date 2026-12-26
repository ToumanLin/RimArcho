//go:build !windows && !linux && cgo

package gui

import "github.com/wailsapp/wails/v3/pkg/application"

func newWindowTheme(preference string) *windowTheme {
	bg, _, _ := framePalette(preference == "dark")
	return &windowTheme{background: bg}
}

func (f *windowTheme) bind(w *application.WebviewWindow) func(bool, string) {
	return func(dark bool, _ string) {
		bg, _, _ := framePalette(dark)
		w.SetBackgroundColour(bg)
	}
}

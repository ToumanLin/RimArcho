//go:build cgo

package gui

import (
	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// linuxFrame is what decides the native side's scheme: GTK's title bar and the colour shown
// before the page draws (16 §8.5). GTK's main thread changes it once the window runs.
var linuxFrame struct {
	theme  string // ui.theme: light, dark or auto
	scheme uint32 // the desktop's color-scheme
}

// frameDark: the theme set in RimArcho, else the desktop's (original: GTK's own preference,
// for a desktop that says nothing).
func frameDark(theme string, scheme uint32, original bool) bool {
	switch theme {
	case "dark":
		return true
	case "light":
		return false
	}
	return preferDarkFor(scheme, original)
}

func newWindowTheme(preference string) *windowTheme {
	linuxFrame.theme = preference
	if preference != "dark" && preference != "light" {
		if conn, err := dbus.ConnectSessionBus(); err == nil {
			linuxFrame.scheme, _ = readScheme(conn)
			conn.Close()
		}
	}
	bg, _, _ := framePalette(frameDark(preference, linuxFrame.scheme, false))
	return &windowTheme{background: bg}
}

func (f *windowTheme) bind(w *application.WebviewWindow) func(bool, string) {
	return func(dark bool, theme string) {
		bg, _, _ := framePalette(dark)
		w.SetBackgroundColour(bg)
		application.InvokeAsync(func() {
			linuxFrame.theme = theme
			setPreferDark()
		})
	}
}

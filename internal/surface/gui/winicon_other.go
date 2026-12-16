//go:build !windows && cgo

package gui

import (
	"runtime"

	"github.com/ToumanLin/RimArcho/internal/icon"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// windowIcon is the application icon for the window (16 §8.6): 64 px, drawn in about 35 ms
// with 9 MB of buffers (256 px took 0.2 s and 65 MB at every start); Pearl with Archo off.
func windowIcon(archo bool) []byte {
	if runtime.GOOS == "darwin" && !archo {
		return icon.MacPearlPNG(128) // the Dock's icon: the bundle's icns has Archo
	}
	return icon.Of(archo, 64)
}

// followArchoIcon follows ui.archo.motion off while the window runs (16 §8.6). macOS: the Dock's
// icon changes at once (the app bundle's icon in Finder keeps Archo). Linux: GTK takes the
// icon when the window is created, and a desktop file names the launcher's, so a change
// shows at the next start.
func followArchoIcon(win *application.WebviewWindow, k *archoIcon, archo bool) {
	k.start(archo, func(archo bool) {
		if runtime.GOOS != "darwin" {
			return
		}
		if archo {
			application.Get().SetIcon(icon.MacPNG(128))
		} else {
			application.Get().SetIcon(icon.MacPearlPNG(128))
		}
	})
}

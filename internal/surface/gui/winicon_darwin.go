//go:build cgo

package gui

import (
	"github.com/ToumanLin/RimArcho/internal/icon"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// followArchoIcon follows ui.archo.motion off while the window runs (16 §8.6): the Dock's icon
// changes at once (the app bundle's icon in Finder keeps Archo).
func followArchoIcon(_ *application.WebviewWindow, k *archoIcon, archo bool) {
	k.start(archo, func(archo bool) {
		if archo {
			application.Get().SetIcon(icon.MacPNG(128))
		} else {
			application.Get().SetIcon(icon.MacPearlPNG(128))
		}
	})
}

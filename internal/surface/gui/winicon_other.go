//go:build !windows && cgo

package gui

import (
	"runtime"

	"github.com/ToumanLin/RimArcho/internal/icon"
)

// windowIcon is the application icon for the window (16 §8.6): 64 px, drawn in about 40 ms
// with 7 MB of buffers; Pearl with Archo off.
func windowIcon(archo bool) []byte {
	if runtime.GOOS == "darwin" && !archo {
		return icon.MacPearlPNG(128) // the Dock's icon: the bundle's icns has Archo
	}
	return icon.Of(archo, 64)
}

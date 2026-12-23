//go:build !windows && cgo

package gui

import (
	"runtime"

	"github.com/ToumanLin/RimArcho/internal/icon"
)

// windowIcon is the application icon for the window (16 §8.6): 64 px, drawn in about 35 ms
// with 9 MB of buffers (256 px took 0.2 s and 65 MB at every start); Pearl with Archo off.
func windowIcon(archo bool) []byte {
	if runtime.GOOS == "darwin" && !archo {
		return icon.MacPearlPNG(128) // the Dock's icon: the bundle's icns has Archo
	}
	return icon.Of(archo, 64)
}

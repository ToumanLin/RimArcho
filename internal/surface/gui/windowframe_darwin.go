//go:build cgo

package gui

import (
	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// setFrame gives the window its frame in one step, without animation. Wails' SetSize on
// macOS animates the frame (setFrame:display:animate:YES) and the animation ends on the old
// origin, so a SetPosition just after it was sometimes undone (seen on the MacBook,
// 2026-12-10). x and y are Wails' coordinates: from the primary screen's top left, frame
// title bar included, as Bounds reads them.
func setFrame(win *application.WebviewWindow, x, y, w, h int) {
	nsw := objc.ID(win.NativeWindow())
	if nsw == 0 {
		return
	}
	application.InvokeSync(func() {
		screens := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("screens"))
		primary := screens.Send(objc.RegisterName("firstObject"))
		if primary == 0 {
			primary = objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("mainScreen"))
		}
		top := objc.Send[macRect](primary, objc.RegisterName("frame")).H
		r := macRect{X: float64(x), Y: top - float64(h) - float64(y), W: float64(w), H: float64(h)}
		nsw.Send(objc.RegisterName("setFrame:display:"), r, true)
	})
}

// macRect is an NSRect: origin, then size, in points from the primary screen's bottom left.
type macRect struct{ X, Y, W, H float64 }

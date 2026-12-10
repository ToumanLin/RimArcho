//go:build !linux && !darwin && (windows || cgo)

package gui

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// The Windows part of the window: it starts hidden and is shown where the player left it
// (platform_linux.go and platform_darwin.go have the Linux and macOS parts).

func platformApp(*app.App, *application.Options) {}

// platformWindow: on Windows the window starts hidden, so it is first seen where it was left.
func platformWindow(_ *app.App, o *application.WebviewWindowOptions) {
	o.Hidden = runtime.GOOS == "windows"
}

// platformStart puts the window back where the player left it once its page has loaded,
// then shows it: when Wails shows a window that is not hidden. Wails knows the screens only
// once it runs, so the place cannot go into the start options.
func platformStart(w *application.App, win *application.WebviewWindow, k *placeKeeper) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	showPlaced(win, events.Windows.WebViewNavigationCompleted, func() { putBackMaximised(w, win, k) })
	return nil
}

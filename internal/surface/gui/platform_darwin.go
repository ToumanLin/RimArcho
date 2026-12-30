//go:build cgo

package gui

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// The macOS window: WKWebView through Wails, with its drop target; it starts hidden and is
// shown where the player left it.

func platformApp(*app.App, *application.Options) {}

// platformWindow turns on Wails' drag destination (wireNativeDrop takes the files) and
// starts the window hidden, so it is first seen where it was left.
func platformWindow(_ *app.App, o *application.WebviewWindowOptions) {
	o.EnableFileDrop = true
	o.Hidden = true
	// WKWebView's Tab stops only at text fields unless the player turned Keyboard navigation
	// on in System Settings; RimArcho's page is used with Tab on every system (16 §3.5).
	o.Mac.WebviewPreferences.TabFocusesLinks.Set(true)
}

// platformStart puts the window back where the player left it once its page has loaded,
// then shows it: when Wails shows a window that is not hidden. Wails makes a new window's
// content Width×Height (less a point) but reads and sets the frame, title bar included, so
// the place does not go into the start options (the window would grow by its title bar at
// each start); setting the frame is exact.
func platformStart(w *application.App, win *application.WebviewWindow, k *placeKeeper) error {
	w.Menu.Set(macMenu())
	showPlaced(win, events.Mac.WebViewDidFinishNavigation, func() { putBackMaximised(w, win, k) })
	return nil
}

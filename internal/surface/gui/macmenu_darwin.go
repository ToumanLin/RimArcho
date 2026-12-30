//go:build cgo

package gui

import (
	"os"
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// macMenu is the menu bar on macOS. Wails' own default also has Reload, Open Developer
// Tools, a zoom RimArcho's interface size does not know of, and Help › Learn More, which
// takes the window to Wails' website with no way back. The Edit menu stays: its items are
// what cmd+c, cmd+v and cmd+a run in a text field.
func macMenu() *application.Menu {
	m := application.NewMenu()
	m.AddRole(application.AppMenu)
	m.AddRole(application.FileMenu) // Close
	m.AddRole(application.EditMenu)
	m.AddSubmenu("View").AddRole(application.ToggleFullscreen)
	m.AddRole(application.WindowMenu)
	return m
}

// noDevTools turns WebKit's inspector off once the page runs, so a text field's menu has no
// Inspect Element: release builds run Wails without its `production` tag, which turns it on
// (16 §8.5). Testing windows (RIMARCHO_DEVTOOLS_PORT) keep it. macOS before 13.3 has no
// inspectable; Wails' older switch stays there.
func noDevTools(win *application.WebviewWindow) {
	if os.Getenv("RIMARCHO_DEVTOOLS_PORT") != "" {
		return
	}
	var once sync.Once
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		once.Do(func() {
			application.InvokeAsync(func() {
				view := objc.ID(win.NativeWindow()).Send(objc.RegisterName("webView"))
				set := objc.RegisterName("setInspectable:")
				if view != 0 && objc.Send[bool](view, objc.RegisterName("respondsToSelector:"), set) {
					view.Send(set, false)
				}
			})
		})
	})
}

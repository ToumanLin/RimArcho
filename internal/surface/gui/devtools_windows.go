//go:build windows || cgo

package gui

import (
	"os"
	"reflect"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Release builds run Wails without its `production` tag, so Wails turns WebView2's DevTools
// on for every web view (webview_window_windows_devtools.go). Text fields keep WebView2's own
// menu for cut, copy and paste (nativemenu.js), and with DevTools on that menu also offers
// Inspect; F12 and ctrl+shift+i open DevTools. noDevTools turns DevTools off again once the
// page runs, also on a web view rebuilt after a failure: Inspect leaves the menu, the keys
// open nothing, and the menu's editing items stay. RIMARCHO_DEVTOOLS_PORT (testing only,
// 17 §4) keeps DevTools, as noDeveloperExtras does on Linux (webkit_linux.go).

// webviewSettings is the part of WebView2's ICoreWebView2Settings that noDevTools changes.
type webviewSettings interface {
	PutAreDevToolsEnabled(bool) error
	Release() uint32
}

// noDevTools switches DevTools off whenever the page's runtime is ready, unless the window
// is a testing window.
func noDevTools(w *application.WebviewWindow) {
	if devToolsWanted() {
		return
	}
	w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		application.InvokeAsync(func() {
			if err := closeDevTools(settingsOf(w)); err != nil {
				application.Get().Logger.Warn("DevTools", "error", err)
			}
		})
	})
}

// devToolsWanted: a test script drives this window over the DevTools protocol (17 §4).
func devToolsWanted() bool { return os.Getenv("RIMARCHO_DEVTOOLS_PORT") != "" }

// closeDevTools turns DevTools off; without settings (another Wails layout) it does nothing.
func closeDevTools(s webviewSettings) error {
	if s == nil {
		return nil
	}
	defer s.Release()
	return s.PutAreDevToolsEnabled(false)
}

// settingsOf is the window's ICoreWebView2Settings, from Wails' *edge.Chromium GetSettings,
// once the web view exists; nil with another Wails layout.
func settingsOf(w any) webviewSettings {
	if !wailsField(w, "chromium", "webview").IsValid() {
		return nil
	}
	v := wailsField(w, "chromium")
	get := reflect.NewAt(v.Type().Elem(), v.UnsafePointer()).MethodByName("GetSettings")
	if !get.IsValid() || get.Type().NumIn() != 0 || get.Type().NumOut() != 2 {
		return nil
	}
	out := get.Call(nil)
	if !out[1].IsNil() || out[0].Kind() != reflect.Pointer || out[0].IsNil() {
		return nil
	}
	s, _ := out[0].Interface().(webviewSettings)
	return s
}

//go:build windows || cgo

package gui

import (
	"reflect"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Wails beta.28 turns on the DevTools Network domain of every window, inside the process, to
// learn when a request is cancelled (request_cancellation_windows.go). With its default limits
// the page process then keeps the body of every response, blob images included, up to 200 MB
// (17 §7.3). Nothing reads those bodies, so keepNoBodies sets both limits to 0 on the same
// session; the events Wails needs stay on.

const (
	networkEnable = "Network.enable"
	noBodies      = `{"maxTotalBufferSize":0,"maxResourceBufferSize":0}`
)

// devTools is the part of Wails' *edge.Chromium that calls its DevTools session.
type devTools interface {
	CallDevTools(method, params string, done func(string, error)) error
}

// keepNoBodies sets the limits whenever the page's runtime is ready: after Wails turned the
// domain on, also on a web view rebuilt after a failure.
func keepNoBodies(w *application.WebviewWindow) {
	w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		application.InvokeAsync(func() { limitBodies(devToolsOf(w)) })
	})
}

// limitBodies asks for no kept bodies; it answers whether it could ask.
func limitBodies(d devTools) bool {
	return d != nil && d.CallDevTools(networkEnable, noBodies, func(string, error) {}) == nil
}

// devToolsOf is the window's *edge.Chromium, once it has its web view (CallDevTools needs
// it); nil with another Wails layout, and then nothing is asked.
func devToolsOf(w any) devTools {
	if !wailsField(w, "chromium", "webview").IsValid() {
		return nil
	}
	v := wailsField(w, "chromium")
	d, _ := reflect.NewAt(v.Type().Elem(), v.UnsafePointer()).Interface().(devTools)
	return d
}

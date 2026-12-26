//go:build windows || cgo

package gui

import (
	"reflect"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Since v3.1 Wails moves the focus to its native window when Tab leaves the page's last
// control, for windows with native controls beside the page. RimArcho's window is all page:
// the focus would vanish there and the page's keys (Escape, F2, ctrl+F) would do nothing
// until the next Tab. keepTabInPage takes Wails' callback away, so WebView2 goes on at the
// page's other end, as it does by itself.
func keepTabInPage(w *application.WebviewWindow) {
	w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		application.InvokeAsync(func() { clearTabOut(w) })
	})
}

// clearTabOut clears edge.Chromium's MoveFocusRequestedCallback; it answers whether the
// field was there (false with another Wails layout, and then Wails keeps its way).
func clearTabOut(w any) bool {
	v := wailsField(w, "chromium")
	if !v.IsValid() {
		return false
	}
	f := reflect.NewAt(v.Type().Elem(), v.UnsafePointer()).Elem().FieldByName("MoveFocusRequestedCallback")
	if !f.IsValid() || !f.CanSet() || f.Kind() != reflect.Func {
		return false
	}
	f.SetZero()
	return true
}

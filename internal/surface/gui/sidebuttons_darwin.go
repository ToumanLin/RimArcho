//go:build cgo

package gui

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The mouse side buttons on the macOS window (16 §3.1 rule 11, §8.5). Wails' WKWebView does
// not tell the page reliably which side button was pressed, so RimArcho reads them before
// AppKit dispatches them: an NSEvent local monitor for the other-button events (macSideStep).
// Back and forward on RimArcho's window are swallowed and a press sends "history-step" to
// the page, which takes the step as the side buttons do on Windows. AppKit is reached through
// purego's Objective-C runtime, not cgo: RimArcho's packages never import "C" (17 §1, D7).

var macSide struct {
	once  sync.Once
	block objc.Block // the monitor's handler, kept for the life of the process
}

// hookMacSideButtons installs the monitor for win's events; step gets -1 or 1 on the main
// thread and must not block it. Main thread only.
func hookMacSideButtons(win unsafe.Pointer, step func(int)) {
	macSide.once.Do(func() {
		selType, selButton, selWindow := objc.RegisterName("type"), objc.RegisterName("buttonNumber"), objc.RegisterName("window")
		macSide.block = objc.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
			if event == 0 || uintptr(objc.Send[objc.ID](event, selWindow)) != uintptr(win) {
				return event
			}
			s, swallow := macSideStep(objc.Send[uint64](event, selType), objc.Send[int64](event, selButton))
			if s != 0 {
				step(s)
			}
			if swallow {
				return 0
			}
			return event
		})
		mask := uint64(1)<<nsOtherMouseDown | uint64(1)<<nsOtherMouseUp
		objc.ID(objc.GetClass("NSEvent")).Send(objc.RegisterName("addLocalMonitorForEventsMatchingMask:handler:"), mask, macSide.block)
	})
}

// wireSideButtons hooks the window once its page runtime is ready. Steps reach the page in
// order through one goroutine, so the main thread never waits on the page.
func wireSideButtons(win *application.WebviewWindow, s *API) {
	var once sync.Once
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		once.Do(func() {
			steps := make(chan int, 16)
			go func() {
				for step := range steps {
					s.send("history-step", step)
				}
			}()
			application.InvokeAsync(func() {
				hookMacSideButtons(win.NativeWindow(), func(step int) {
					select {
					case steps <- step:
					default: // the page is far behind; drop the press
					}
				})
			})
		})
	})
}

//go:build cgo

package gui

import (
	"errors"
	"log"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// Wails v3.2.0 does not pass on WebKitGTK's web-process-terminated signal, so RimArcho
// connects it to the web view itself, through purego (sidebuttons_linux.go says why).

var reviveGTK struct {
	once     sync.Once
	err      error
	reload   func(webView uintptr)
	callback uintptr
	ended    func(webView uintptr, reason int32) // the one window's
}

// webProcessEndedByAPI is WEBKIT_WEB_PROCESS_TERMINATED_BY_API: RimArcho ended it itself.
const webProcessEndedByAPI = 2

func webProcessReason(reason int32) string {
	switch reason {
	case 0:
		return "crashed"
	case 1:
		return "used too much memory"
	}
	return "ended"
}

// revivePage loads the page again when its process ends (pageRevival). Call it on GTK's main
// thread once the window exists and before the page can end.
func revivePage(w *application.App, win *application.WebviewWindow) error {
	reviveGTK.once.Do(func() {
		if reviveGTK.err = loadGTK(); reviveGTK.err != nil {
			return
		}
		sym, err := purego.Dlsym(purego.RTLD_DEFAULT, "webkit_web_view_reload")
		if err != nil {
			reviveGTK.err = err
			return
		}
		purego.RegisterFunc(&reviveGTK.reload, sym)
		// void (WebKitWebView*, WebKitWebProcessTerminationReason, gpointer)
		reviveGTK.callback = purego.NewCallback(func(webView, reason, _ uintptr) uintptr {
			if f := reviveGTK.ended; f != nil {
				f(webView, int32(reason))
			}
			return 0
		})
	})
	if reviveGTK.err != nil {
		return reviveGTK.err
	}
	webView := findWebView(uintptr(win.NativeWindow()))
	if webView == 0 {
		return errors.New("no web view")
	}
	var revival pageRevival
	reviveGTK.ended = func(webView uintptr, reason int32) {
		if reason == webProcessEndedByAPI {
			return
		}
		again := revival.ended(time.Now())
		log.Printf("the window's page process %s; loading the page again: %v", webProcessReason(reason), again)
		// after the signal: WebKitGTK is still taking the old process down
		if again {
			application.InvokeAsync(func() { reviveGTK.reload(webView) })
			return
		}
		d := w.Dialog.Question().SetTitle("RimArcho").SetMessage(view.T("RimArcho's window keeps crashing, so it was not loaded again.\n\nA screen reader or another program that reads the window can cause this. Try again, or use archo in a terminal. Your Mods and lists are not affected."))
		d.AddButton(view.T("Quit RimArcho")).OnClick(func() { win.Close() })
		d.SetDefaultButton(d.AddButton(view.T("Load the window again")).OnClick(func() {
			revival.asked()
			application.InvokeAsync(func() { reviveGTK.reload(webView) })
		}))
		d.Show()
	}
	if gtk.signalConnectData(webView, "web-process-terminated", reviveGTK.callback, 0, 0, 0) == 0 {
		return errors.New("web-process-terminated not connected")
	}
	return nil
}

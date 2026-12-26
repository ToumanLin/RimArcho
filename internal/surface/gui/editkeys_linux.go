//go:build cgo

package gui

import (
	"errors"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The undo and redo keys reach the page before Wails' GTK key handler (editkeys.go). Wails'
// handler sits on the web view and drops the repeats of a held key before any binding, so
// ctrl+z held down would undo one step only (seen with Wails v3.2.0 on Linux-Test). GTK
// hands a key press to the toplevel window first, so RimArcho connects a `key-press-event`
// handler there: for ctrl+z and ctrl+shift+z it runs the binding's script and returns TRUE,
// so neither Wails nor WebKitGTK sees the key. The window's KeyBindings (platform_linux.go)
// stay as a fallback for a window this hook could not reach. GTK is reached through purego
// (sidebuttons_linux.go says why).

var editGTK struct {
	once     sync.Once
	err      error
	keyval   func(event uintptr, keyval *uint32) int32
	state    func(event uintptr, state *uint32) int32
	callback uintptr
	mu       sync.Mutex
	run      map[uintptr]func(js string)
	next     uintptr
}

func loadEditGTK() error {
	editGTK.once.Do(func() {
		if editGTK.err = loadGTK(); editGTK.err != nil {
			return
		}
		for name, fn := range map[string]any{"gdk_event_get_keyval": &editGTK.keyval, "gdk_event_get_state": &editGTK.state} {
			sym, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
			if err != nil {
				editGTK.err = err
				return
			}
			purego.RegisterFunc(fn, sym)
		}
		editGTK.run = map[uintptr]func(string){}
		editGTK.callback = purego.NewCallback(onEditKey)
	})
	return editGTK.err
}

// onEditKey is the GTK signal handler: gboolean (GtkWidget*, GdkEventKey*, gpointer), on
// GTK's main thread.
func onEditKey(_, event, data uintptr) uintptr {
	var keyval, state uint32
	if event == 0 || editGTK.keyval(event, &keyval) == 0 || editGTK.state(event, &state) == 0 {
		return 0
	}
	js, ok := editKeyFor(keyval, state)
	if !ok {
		return 0
	}
	editGTK.mu.Lock()
	run := editGTK.run[data]
	editGTK.mu.Unlock()
	if run == nil {
		return 0
	}
	run(js)
	return 1
}

// hookEditKeys connects the handler to a toplevel GTK window. Main thread only.
func hookEditKeys(window uintptr, run func(js string)) error {
	if err := loadEditGTK(); err != nil {
		return err
	}
	if window == 0 {
		return errors.New("no window")
	}
	editGTK.mu.Lock()
	editGTK.next++
	id := editGTK.next
	editGTK.run[id] = run
	editGTK.mu.Unlock()
	if gtk.signalConnectData(window, "key-press-event", editGTK.callback, id, 0, 0) == 0 {
		return errors.New("key-press-event not connected")
	}
	return nil
}

// wireEditKeys hooks the window once its page runtime is ready; the script runs off GTK's
// main thread, so the key handler never waits on the page.
func wireEditKeys(win *application.WebviewWindow) {
	var once sync.Once
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		once.Do(func() {
			application.InvokeAsync(func() {
				err := hookEditKeys(uintptr(win.NativeWindow()), func(js string) { go win.ExecJS(js) })
				if err != nil {
					application.Get().Logger.Warn("undo and redo keys", "error", err)
				}
			})
		})
	})
}

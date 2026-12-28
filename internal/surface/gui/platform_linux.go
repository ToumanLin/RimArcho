//go:build cgo

package gui

import (
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// The Linux window (16 §8.2 "Linux"): GTK 3 and WebKitGTK 4.1 through Wails.

// webkitFloor is the oldest WebKitGTK the window runs on (16 §8.1): the page's CSS needs it.
const webkitFloor = "2.44"

// unavailable is why the window cannot open on this system; its text is complete, so the
// error box shows it as it is (cli.windowFailureText).
type unavailable struct{ text string }

func (e *unavailable) Error() string     { return e.text }
func (e *unavailable) Unavailable() bool { return true }

// platformApp sets what must be in place before Wails starts GTK.
func platformApp(_ *app.App, o *application.Options) {
	// WebKitGTK's DMA-BUF renderer draws a blank page on some drivers (VMware's SVGA, for one);
	// Wails turns it off only for NVIDIA. Off while the window is experimental; a player who
	// wants it sets WEBKIT_DISABLE_DMABUF_RENDERER=0.
	if os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") == "" {
		os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
	}
	// Wails' own handler quits the application from a signal, and WebKit's page process then
	// dies with SIGTRAP (a crash report); closeOnSignal closes the window instead.
	o.DisableDefaultSignalHandler = true
	// The window class and Wayland app id, whatever the program file is called (archo gui
	// in a cgo build): rimarcho.desktop's StartupWMClass matches it.
	o.Linux.ProgramName = "rimarcho"
	// Before GTK and WebKitGTK start: every signal handler on Go's signal stack (signals_linux.go).
	holdChildWatch()
	onSignalStack()
}

// platformWindow sets the main window's Linux options. It starts hidden: fitWindow sizes it
// to the screen, then shows it.
func platformWindow(a *app.App, o *application.WebviewWindowOptions) {
	o.EnableFileDrop = true // Wails' GTK drop target; wireNativeDrop takes the files
	if cmds.Setting(a, "ui.gpu") == "off" {
		o.Linux.WebviewGpuPolicy = application.WebviewGpuPolicyNever // 16 §2.14
	}
	o.Hidden = true
	o.KeyBindings = editKeyBindings() // ctrl+z and ctrl+shift+z reach the page (editkeys.go)
}

// editKeyBindings hands the undo and redo keys Wails' GTK handler consumes back to the page.
func editKeyBindings() map[string]func(application.Window) {
	m := map[string]func(application.Window){}
	for acc, js := range editKeyAccelerators() {
		m[acc] = func(w application.Window) { w.ExecJS(js) }
	}
	return m
}

// platformStart runs after the window is made and before Wails runs: it refuses an old
// WebKitGTK, fits the window to the screen once GTK is up, and closes it on a signal.
func platformStart(w *application.App, win *application.WebviewWindow, k *placeKeeper) error {
	version, _ := w.Env.Info().PlatformInfo["webkit2gtk-runtime"].(string)
	w.Logger.Info("WebKitGTK", "version", version, "needed", webkitFloor)
	if version != "" && versionBelow(version, webkitFloor) {
		return &unavailable{view.Tf("RimArcho's window needs WebKitGTK %s or newer, and this system has %s.\n\nUpdate the system's WebKitGTK (the libwebkit2gtk-4.1-0 package on Ubuntu and Debian), or use archo in a terminal: the same manager as a text interface, which needs no WebKitGTK.", webkitFloor, version)}
	}
	shown := make(chan struct{})
	w.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		keepSignalsOnStack(w)
		application.InvokeSync(func() {
			if err := revivePage(w, win); err != nil {
				w.Logger.Warn("page revival", "error", err)
			}
		})
		followDesktopScheme() // before the page reads prefers-color-scheme
		fitWindow(w, win, k)
		close(shown)
	})
	// WebKitGTK has started its helper processes and JavaScriptCore by the time the page runs.
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { keepSignalsOnStack(w) })
	noDeveloperExtras(win) // no Inspect Element in the text fields' menu (16 §8.5)
	hideTooltips(win)      // no tooltip left drawn after alt+tab or a screen change
	go func() {
		// not scheduled: shows the window if GTK's start event never came (a fail-safe, not polling)
		select {
		case <-shown:
		case <-time.After(5 * time.Second):
			win.Show()
		}
	}()
	closeOnSignal(w, win)
	return nil
}

// keepSignalsOnStack repeats onSignalStack once GTK and WebKitGTK are up and logs what it
// moved: a handler there that Wails left off the signal stack.
func keepSignalsOnStack(w *application.App) {
	if fixed := onSignalStack(); len(fixed) > 0 {
		w.Logger.Info("signal handlers moved to the signal stack", "signals", fixed)
	}
}

// fitWindow puts the window where the player left it (putBack: on a screen, title bar
// included), maximised again if it was; otherwise it sizes the window to at most 90% of the
// screen's work area, keeping the default 1440×880 where it fits, and centres it in the
// work area, or opens it maximised where that would fill most of a small screen (fillsScreen).
// Then it shows it. Windows centres it by itself. Wails' Linux GetScreen and
// Center use the whole monitor, top bar and dock included, so the work area comes from
// Wails' screen list (gdk_monitor_get_workarea) of the primary monitor, where a new window
// opens. The place is set before the window is shown: mutter maximises a window this large
// when a program moves it once it is shown. On Wayland GTK can neither move the window nor
// read its place: the saved place is 0,0, moving does nothing, and the size and maximised
// state still come back.
func fitWindow(w *application.App, win *application.WebviewWindow, k *placeKeeper) {
	if placed, max := putBack(w, win, k, titleBar); placed {
		win.Show()
		if max {
			maximiseShown(win.IsMaximised, func() { win.Maximise() }, time.Sleep)
		}
		return
	}
	s := w.Screen.GetPrimary()
	if s == nil {
		win.Show()
		return
	}
	x, y, width, height := fitBounds(1440, 880, s.WorkArea)
	small := fillsScreen(width, height, s.WorkArea)
	if small { // the frame that restoring the maximised window gives
		x, y, width, height = fitBounds(s.WorkArea.Width*5/6, s.WorkArea.Height*5/6-titleBar, s.WorkArea)
	}
	win.SetSize(width, height)
	win.SetPosition(x, y)
	win.Show()
	if small {
		maximiseShown(win.IsMaximised, func() { win.Maximise() }, time.Sleep)
	}
}

// maximiseShown maximises the window that was just shown. mutter drops a maximise asked for
// before the window is mapped, which on a cold start comes well after Show returns: it is asked
// for again until it holds, for at most three seconds. It returns at once.
func maximiseShown(is func() bool, maximise func(), sleep func(time.Duration)) {
	maximise()
	go func() {
		for range 15 {
			sleep(200 * time.Millisecond)
			if is() {
				return
			}
			maximise()
		}
	}()
}

// fillsScreen: the window with its title bar covers over 80% of the work area. mutter
// maximises such a window by itself at its first move or resize (1280×800, 1366×768), so
// RimArcho opens it maximised; the frame it restores to is smaller and stays as it is.
func fillsScreen(width, height int, area application.Rect) bool {
	return area.Width > 0 && area.Height > 0 && width*(height+titleBar)*10 > area.Width*area.Height*8
}

// titleBar is the height the window manager's title bar adds above the page on X11 (GNOME's,
// 37 px); its real height is known only once the window is shown. Other window managers
// draw 24–37 px, so the window stays within a few pixels of the centre.
const titleBar = 37

// fitBounds is the window's place in a work area: fitSize's size, centred in the area with
// its title bar. x and y are the frame's top left, as GTK's move takes them.
func fitBounds(width, height int, area application.Rect) (x, y, w, h int) {
	w, h = fitSize(width, height, area.Width, area.Height)
	if area.Width <= 0 || area.Height <= 0 {
		return area.X, area.Y, w, h
	}
	return area.X + max(0, (area.Width-w)/2), area.Y + max(0, (area.Height-h-titleBar)/2), w, h
}

// fitSize is the window size for a work area: the default where it fits in 90% of the area,
// else 90% of it, never below the window's minimum (720×480).
func fitSize(width, height, areaW, areaH int) (int, int) {
	if areaW <= 0 || areaH <= 0 {
		return width, height
	}
	return max(720, min(width, areaW*9/10)), max(480, min(height, areaH*9/10))
}

// closeOnSignal: SIGTERM, SIGINT and SIGHUP close the window as its close button does
// (WindowClosing, so a running uninstall can still refuse); a second one quits.
func closeOnSignal(w *application.App, win *application.WebviewWindow) {
	ch := make(chan os.Signal, 3)
	signal.Notify(ch, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	go func() {
		<-ch
		win.Close()
		<-ch
		w.Quit()
	}()
}

// versionBelow compares dotted versions ("2.42.5" < "2.44").
func versionBelow(v, floor string) bool {
	a, b := strings.Split(v, "."), strings.Split(floor, ".")
	for i := range max(len(a), len(b)) {
		x, y := part(a, i), part(b, i)
		if x != y {
			return x < y
		}
	}
	return false
}

func part(p []string, i int) int {
	if i >= len(p) {
		return 0
	}
	n, _ := strconv.Atoi(p[i])
	return n
}

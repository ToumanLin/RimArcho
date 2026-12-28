//go:build windows || cgo

// Package gui is the desktop interface (08): a Wails v3 window with plain HTML, CSS and
// JavaScript (assets/, embedded), over the same internal/view models as the TUI.
package gui

import (
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/buildinfo"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/icon"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/onewindow"
	"github.com/ToumanLin/RimArcho/internal/opener"
	"github.com/ToumanLin/RimArcho/internal/perftrace"
	"github.com/ToumanLin/RimArcho/internal/view"
)

//go:embed assets
var assets embed.FS

// Options for Run.
type Options struct {
	App *app.App
	// Window is this process's claim to be the data folder's one window (nil: none).
	Window *onewindow.Window
}

// Run opens the window and returns when it is closed.
func Run(o Options) error {
	if app.IsChild() {
		// a helper RimArcho started never opens a window: that would start helpers again (17 §3)
		return fmt.Errorf("refusing to open a window from a RimArcho helper process (%s is set)", app.ChildEnvVar)
	}
	perftrace.Mark("gui-enter")
	a := o.App
	view.SetLang(cmds.Setting(a, "ui.lang"))
	a.LazyLog = true // the newest log is parsed when Can it run opens (as in the TUI)
	a.LogCacheOnly = true
	tuneProcess(a)
	logToFile(a.Home)
	api := newAPI(a)
	defer api.Close()
	api.free.on = true
	watchLive()
	page, err := PageHandler(api)
	if err != nil {
		return err
	}
	iconDone := perftrace.Span("window-icon")
	archo := cmds.Setting(a, "ui.archo.motion") != "off" // Pearl without her (16 §8.6)
	ico := windowIcon(archo)
	iconDone()
	debug.FreeOSMemory() // the drawing's buffers
	opts := application.Options{
		Name:       "RimArcho",
		Icon:       ico, // used when the exe has no icon resource (development builds, 16 §8.6)
		Services:   []application.Service{application.NewService(api)},
		Transport:  newReplyTransport(), // replies reach the page through Reply (reply.go)
		Assets:     application.AssetOptions{Handler: page, Middleware: app.SealResponsePipes},
		ShouldQuit: api.allowClose,
		Windows: application.WindowsOptions{
			// WebView2's profile lives in RimArcho's data directory, not %APPDATA%\RimArcho.exe.
			WebviewUserDataPath:   filepath.Join(a.Home, "webview2"),
			AdditionalBrowserArgs: BrowserArgs(cmds.Setting(a, "ui.gpu") != "off"),
			WndProcInterceptor:    api.uninstallSessionEnd,
		},
	}
	quitWithWindow(&opts)
	platformApp(a, &opts)
	w := application.New(opts)
	api.setEmit(func(name string, data any) { w.Event.Emit(name, data) })
	api.x.native = wailsNative{w}
	api.quit = w.Quit
	api.leave = o.Window.Close
	frame := newWindowTheme(cmds.Setting(a, "ui.theme"))
	// Composition hosting lets Windows hit-test RimArcho's maximize button for Snap Layouts.
	frame.options.WebView2CompositionHosting = true
	winOpts := application.WebviewWindowOptions{
		Title: "RimArcho", Width: 1440, Height: 880, MinWidth: windowMinW, MinHeight: windowMinH, URL: perfURL(),
		Frameless:        runtime.GOOS == "windows",
		Zoom:             ZoomFactor(a), // settings › interface size (16 §2.14)
		BackgroundColour: frame.background,
		Windows:          frame.options,
		// The page draws its own menus. Without the `production` build tag Wails ignores this,
		// so nativemenu.js cancels the browser menu too (16 §8.5).
		DefaultContextMenuDisabled: true,
	}
	platformWindow(a, &winOpts)
	place := newPlaceKeeper(func() string { return a.Store.Meta(placeKey()) },
		func(v string) { _ = a.Store.SetMeta(placeKey(), v) })
	defer place.flush() // where the window was when it closed
	// macOS ends the process from inside AppKit's terminate, so Run's defers never run there:
	// the place is saved by Wails' shutdown tasks too (flush saves once).
	w.OnShutdown(place.flush)
	w.OnShutdown(o.Window.Close)
	w.OnShutdown(api.finishBeta)
	win := w.Window.NewWithOptions(winOpts)
	if err := platformStart(w, win, place); err != nil {
		return err
	}
	followPlace(win, place)
	followArchoIcon(win, &api.icon, archo)
	win.RegisterHook(events.Common.WindowClosing, api.guardWindowClose)
	wireNativeDrop(win, api)                              // files and links dropped on the window (16 §2.18)
	wireSideButtons(win, api)                             // mouse back and forward on Linux (16 §3.1 rule 11)
	wireEditKeys(win)                                     // ctrl+z and ctrl+shift+z past Wails' GTK key handler (16 §3.1 rule 6)
	followDesktops(win, opts.Windows.WebviewUserDataPath) // WebView2's popup stays on the window's virtual desktop (16 §8.2)
	api.uninstall.shutdownBlock = uninstallShutdownBlock(win)
	win.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) { perftrace.Mark("window-show") })
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { perftrace.Mark("webview-runtime-ready") })
	api.windowTheme = frame.bind(win)
	api.zoom.last, api.zoom.set = ZoomFactor(a), func(f float64) { win.SetZoom(f) }
	api.memTarget = lowMemoryWhenAway(win)
	// the outside-change watcher looks less often while nobody can see the window (04 §1.6)
	for e, hidden := range map[events.WindowEventType]bool{events.Common.WindowMinimise: true, events.Common.WindowHide: true,
		events.Common.WindowUnMinimise: false, events.Common.WindowRestore: false, events.Common.WindowShow: false} {
		win.OnWindowEvent(e, func(*application.WindowEvent) { api.hidden.Store(hidden) })
	}
	o.Window.OnShow(func(done func()) { // a second start (16 §8.1)
		application.InvokeSync(func() {
			if win.IsMinimised() {
				win.UnMinimise()
			}
			win.Show()
			win.Focus()
		})
		done()
	})
	keepNoBodies(win)
	keepTabInPage(win) // Tab goes round inside the page (Windows)
	noDevTools(win)    // no Inspect, F12 or ctrl+shift+i in players' windows (16 §8.5)
	perftrace.Mark("window-run")
	return w.Run()
}

// quitWithWindow: closing RimArcho's only window ends the program on every system (16 §8.2).
// Wails quits on Windows and Linux by default; on macOS it keeps a windowless process, which
// a second start would run beside, so RimArcho asks AppKit to terminate after the last window.
// A running uninstall still refuses: WindowClosing (guardWindowClose) cancels the close, and
// ShouldQuit (allowClose) refuses the terminate.
func quitWithWindow(o *application.Options) {
	o.Mac.ApplicationShouldTerminateAfterLastWindowClosed = true
	o.Windows.DisableQuitOnLastWindowClosed = false
	o.Linux.DisableQuitOnLastWindowClosed = false
}

// BrowserArgs are WebView2's command-line switches (17 §7.3). Always: the network service
// runs inside the browser process (the page loads nothing from the network, 16 §8.2) and
// there is one renderer, which saves a process of about 7 MB. Without GPU acceleration
// (ui.gpu off, 16 §2.14) the GPU process goes too and the page is drawn in software.
// WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS has no effect under Wails, so they go here.
func BrowserArgs(gpu bool) []string {
	args := []string{"--enable-features=NetworkServiceInProcess2", "--renderer-process-limit=1"}
	if !gpu {
		args = append(args, "--disable-gpu", "--disable-gpu-compositing", "--in-process-gpu")
	}
	// Testing only (17 §4): RIMARCHO_DEVTOOLS_PORT opens WebView2's DevTools protocol on
	// 127.0.0.1 so a test script can drive the real window, for example in the test VM.
	// Unset for players, so nothing listens.
	if port := os.Getenv("RIMARCHO_DEVTOOLS_PORT"); port != "" {
		args = append(args, "--remote-debugging-port="+port)
	}
	return args
}

// NewAPI makes the service for an app; emit receives its events (scan, analyze). The
// window uses it, and so does the development harness (spikes/guidev).
func NewAPI(a *app.App, emit func(name string, data any)) *API {
	api := newAPI(a)
	api.setEmit(emit)
	return api
}

// PageHandler serves the page, the thumbnails (/preview/<id>) and the description images
// (/img?u=<url>) from the local caches; nothing remote is loaded by the page (16 §8.2).
func PageHandler(api *API) (http.Handler, error) {
	files, err := fs.Sub(assets, "assets")
	if err != nil {
		return nil, err
	}
	return handler(api, files), nil
}

// previewOf makes a thumbnail; a test replaces it to hold one open.
var previewOf = (*app.App).PreviewOf

func handler(api *API, files fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/preview/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/preview/")
		api.mu.Lock()
		st := api.boardState()
		var target *app.PreviewTarget
		if st != nil && st.Ix.ByID[id] != nil {
			t := api.a.PreviewTargetOf(st.Ix, st.Ix.ByID[id])
			target = &t
		}
		api.mu.Unlock()
		// Making a thumbnail decodes the full picture (tens of milliseconds for a large
		// one); page calls do not wait for it (16 §8.4).
		var path string
		var err error = app.ErrNoPreview
		if target != nil {
			switch r.URL.Query().Get("w") {
			case "thumb":
				path, err = api.a.PreviewThumbOf(*target)
			case "row": // the rows' cover pictures (ui.thumbs, 16 §2.5)
				scale := 1
				if r.URL.Query().Get("s") == "2" {
					scale = 2
				}
				path, err = api.a.PreviewRowOf(r.Context(), *target, scale)
				if err == nil {
					// the name changes with the picture: the page may keep it a week
					w.Header().Set("Cache-Control", "max-age=604800")
					http.ServeFile(w, r, path)
					return
				}
			default:
				path, _, _, err = previewOf(api.a, *target)
			}
		}
		serveFile(w, r, path, err)
	})
	mux.HandleFunc("/img", func(w http.ResponseWriter, r *http.Request) {
		// Lazy images are requested as they come into view. Keep speculative
		// loads behind them and leave the download switch to the cache miss.
		priority := netcfg.PriorityVisible
		if strings.HasPrefix(r.Header.Get("Sec-Purpose"), "prefetch") || r.Header.Get("Purpose") == "prefetch" {
			priority = netcfg.PriorityBackground
		}
		ctx := netcfg.WithPriority(r.Context(), priority)
		path, _, _, err := api.a.DescImageContext(ctx, r.URL.Query().Get("u"))
		// The WebView cache would key on the full, possibly signed source URL.
		w.Header().Set("Cache-Control", "no-store")
		if err != nil || path == "" {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, path)
	})
	mux.HandleFunc("/bg", api.serveBg)
	mux.HandleFunc("/looktex/", api.serveLookTex)
	for path, size := range map[string]int{"/icon.svg": 256, "/icon-small.svg": 16} {
		svg := []byte(icon.SVG(size))
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Write(svg)
		})
	}
	mux.HandleFunc("/archo/archo-s/pat/all", func(w http.ResponseWriter, r *http.Request) { serveTouch(w, r, files) })
	files2 := application.BundledAssetFileServer(files)
	archoETag := fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(buildinfo.String())))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'")
		if strings.HasPrefix(r.URL.Path, "/archo/") {
			// Unhashed paths must revalidate across upgrades. ServeContent in Wails'
			// file server handles If-None-Match (including lists and weak tags).
			// Wails strips conditional headers on Windows to avoid a WebView2 304
			// hang, so native windows currently receive the full response.
			w.Header().Set("Cache-Control", "no-cache")
			if info, err := fs.Stat(files, strings.TrimPrefix(r.URL.Path, "/")); err == nil && info.Mode().IsRegular() {
				w.Header().Set("ETag", archoETag)
			}
		}
		files2.ServeHTTP(w, r)
	}))
	return mux
}

// serveTouch answers every touch picture in one response, one WebP after another by name, as
// they are (16 §7.1 "Touch"). Each says its own length, so js/archopat.js can split them. One
// request instead of many: the page process keeps a record of each (16 §10 "Figure memory").
func serveTouch(w http.ResponseWriter, r *http.Request, files fs.FS) {
	names, err := fs.Glob(files, "archo/archo-s/pat/*.webp") // sorted
	if err != nil || len(names) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	for _, name := range names {
		b, err := fs.ReadFile(files, name)
		if err != nil {
			return // the page finds too few and turns touching off
		}
		if _, err := w.Write(b); err != nil {
			return
		}
	}
}

func serveFile(w http.ResponseWriter, r *http.Request, path string, err error) {
	if err != nil || path == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "max-age=86400")
	http.ServeFile(w, r, path)
}

// openURL opens a link in the system browser.
// A variable so tests can never start the real program (noopen_test.go).
var openURL = func(u string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	case "darwin":
		return openWith(exec.Command("open", u), u)
	}
	return openWith(exec.Command("xdg-open", u), u)
}

// openWith runs an opener for target and says when it failed (xdg-open with no handler
// exits non-zero), so the page shows the failure and not "opened".
func openWith(cmd *exec.Cmd, target string) error {
	if err := opener.Run(cmd); err != nil {
		return errors.New(view.Tf("Couldn't open %s  %v", target, err))
	}
	return nil
}

func perfURL() string {
	if os.Getenv("RIMARCHO_PERF") != "" {
		return "/?perf=1"
	}
	return "/"
}

// logToFile also sends the standard log (a task's panic and its stack, warnings) to
// <data>/logs/gui.log: the Windows window has no console, so stderr alone loses them. The
// file comes first: writing to a missing stderr fails, and MultiWriter stops at the first
// failed writer. It returns the file (nil when it cannot be opened).
func logToFile(home string) *os.File {
	dir := filepath.Join(home, "logs")
	if os.MkdirAll(dir, 0o755) != nil {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(dir, "gui.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil
	}
	log.SetOutput(io.MultiWriter(f, os.Stderr))
	return f
}

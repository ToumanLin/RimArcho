//go:build linux && cgo

package accounts

// The Linux login window (11 §4): a GTK window holding a WebKitGTK 4.1 web view, in
// rimarcho's helper process. GTK, WebKitGTK and libsoup are already loaded into rimarcho
// (Wails links them), so their functions are looked up with RTLD_DEFAULT and called through
// purego: RimArcho's packages never import "C" (17 §1, D7). As on Windows there is no script
// execution, web-message handler, host object or inspector: the profile is ephemeral (kept in
// memory and gone when the window closes), developer tools are off, downloads, popups,
// permission requests and the context menu are refused, navigation stays on the site, and the
// cookies are read once, when the player closes the window.

import (
	"net/http"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

var wk struct {
	once sync.Once
	err  error

	gtkInitCheck     func(argc, argv uintptr) bool
	windowNew        func(kind int32) uintptr
	windowSetTitle   func(w uintptr, title string)
	windowSetSize    func(w uintptr, width, height int32)
	containerAdd     func(c, child uintptr)
	widgetShowAll    func(w uintptr)
	widgetDestroy    func(w uintptr)
	gtkMain          func()
	gtkMainQuit      func()
	signalConnect    func(instance uintptr, signal string, handler, data, destroy uintptr, flags int32) uint64
	dataManagerEphem func() uintptr
	contextNew       func(manager uintptr) uintptr
	viewNew          func(context uintptr) uintptr
	viewSettings     func(view uintptr) uintptr
	setDevExtras     func(settings uintptr, on bool)
	setJSWindows     func(settings uintptr, on bool)
	viewLoad         func(view uintptr, uri string)
	viewURI          func(view uintptr) string
	viewStop         func(view uintptr)
	cookieManager    func(context uintptr) uintptr
	addCookie        func(manager, cookie, cancellable, callback, data uintptr)
	addCookieFinish  func(manager, result, gerror uintptr) bool
	getCookies       func(manager uintptr, uri string, cancellable, callback, data uintptr)
	getCookiesFinish func(manager, result, gerror uintptr) uintptr
	policyIgnore     func(decision uintptr)
	navAction        func(decision uintptr) uintptr
	actionRequest    func(action uintptr) uintptr
	requestURI       func(request uintptr) string
	permissionDeny   func(request uintptr)
	downloadCancel   func(download uintptr)
	soupNew          func(name, value, domain, path string, maxAge int32) uintptr
	soupSetSecure    func(c uintptr, on bool)
	soupSetHTTPOnly  func(c uintptr, on bool)
	soupSetSameSite  func(c uintptr, policy int32)
	soupSetExpires   func(c, when uintptr)
	soupName         func(c uintptr) string
	soupValue        func(c uintptr) string
	soupDomain       func(c uintptr) string
	soupPath         func(c uintptr) string
	soupExpires      func(c uintptr) uintptr
	soupSecure       func(c uintptr) bool
	soupHTTPOnly     func(c uintptr) bool
	soupSameSite     func(c uintptr) int32
	soupFree         func(c uintptr)
	dateFromUnix     func(t int64) uintptr
	dateToUnix       func(d uintptr) int64
	dateUnref        func(d uintptr)
	listLength       func(l uintptr) uint32
	listNth          func(l uintptr, n uint32) uintptr
	listFree         func(l uintptr)
	errorFree        func(e uintptr)
	objectUnref      func(o uintptr)
	terminateWeb     func(view uintptr)
	iterate          func(ctx uintptr, block bool) bool
}

// loadWebKit binds the GTK 3, WebKitGTK 4.1, libsoup 3 and GLib functions the window calls.
func loadWebKit() error {
	wk.once.Do(func() {
		bind := func(fn any, name string) {
			if wk.err != nil {
				return
			}
			sym, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
			if err != nil {
				wk.err = helperFailure("GTK or WebKitGTK 4.1 not available", 0)
				return
			}
			purego.RegisterFunc(fn, sym)
		}
		bind(&wk.gtkInitCheck, "gtk_init_check")
		bind(&wk.windowNew, "gtk_window_new")
		bind(&wk.windowSetTitle, "gtk_window_set_title")
		bind(&wk.windowSetSize, "gtk_window_set_default_size")
		bind(&wk.containerAdd, "gtk_container_add")
		bind(&wk.widgetShowAll, "gtk_widget_show_all")
		bind(&wk.widgetDestroy, "gtk_widget_destroy")
		bind(&wk.gtkMain, "gtk_main")
		bind(&wk.gtkMainQuit, "gtk_main_quit")
		bind(&wk.signalConnect, "g_signal_connect_data")
		bind(&wk.dataManagerEphem, "webkit_website_data_manager_new_ephemeral")
		bind(&wk.contextNew, "webkit_web_context_new_with_website_data_manager")
		bind(&wk.viewNew, "webkit_web_view_new_with_context")
		bind(&wk.viewSettings, "webkit_web_view_get_settings")
		bind(&wk.setDevExtras, "webkit_settings_set_enable_developer_extras")
		bind(&wk.setJSWindows, "webkit_settings_set_javascript_can_open_windows_automatically")
		bind(&wk.viewLoad, "webkit_web_view_load_uri")
		bind(&wk.viewURI, "webkit_web_view_get_uri")
		bind(&wk.viewStop, "webkit_web_view_stop_loading")
		bind(&wk.cookieManager, "webkit_web_context_get_cookie_manager")
		bind(&wk.addCookie, "webkit_cookie_manager_add_cookie")
		bind(&wk.addCookieFinish, "webkit_cookie_manager_add_cookie_finish")
		bind(&wk.getCookies, "webkit_cookie_manager_get_cookies")
		bind(&wk.getCookiesFinish, "webkit_cookie_manager_get_cookies_finish")
		bind(&wk.policyIgnore, "webkit_policy_decision_ignore")
		bind(&wk.navAction, "webkit_navigation_policy_decision_get_navigation_action")
		bind(&wk.actionRequest, "webkit_navigation_action_get_request")
		bind(&wk.requestURI, "webkit_uri_request_get_uri")
		bind(&wk.permissionDeny, "webkit_permission_request_deny")
		bind(&wk.downloadCancel, "webkit_download_cancel")
		bind(&wk.soupNew, "soup_cookie_new")
		bind(&wk.soupSetSecure, "soup_cookie_set_secure")
		bind(&wk.soupSetHTTPOnly, "soup_cookie_set_http_only")
		bind(&wk.soupSetSameSite, "soup_cookie_set_same_site_policy")
		bind(&wk.soupSetExpires, "soup_cookie_set_expires")
		bind(&wk.soupName, "soup_cookie_get_name")
		bind(&wk.soupValue, "soup_cookie_get_value")
		bind(&wk.soupDomain, "soup_cookie_get_domain")
		bind(&wk.soupPath, "soup_cookie_get_path")
		bind(&wk.soupExpires, "soup_cookie_get_expires")
		bind(&wk.soupSecure, "soup_cookie_get_secure")
		bind(&wk.soupHTTPOnly, "soup_cookie_get_http_only")
		bind(&wk.soupSameSite, "soup_cookie_get_same_site_policy")
		bind(&wk.soupFree, "soup_cookie_free")
		bind(&wk.dateFromUnix, "g_date_time_new_from_unix_utc")
		bind(&wk.dateToUnix, "g_date_time_to_unix")
		bind(&wk.dateUnref, "g_date_time_unref")
		bind(&wk.listLength, "g_list_length")
		bind(&wk.listNth, "g_list_nth_data")
		bind(&wk.listFree, "g_list_free")
		bind(&wk.errorFree, "g_error_free")
		bind(&wk.objectUnref, "g_object_unref")
		bind(&wk.terminateWeb, "webkit_web_view_terminate_web_process")
		bind(&wk.iterate, "g_main_context_iteration")
	})
	return wk.err
}

// linuxLogin is the state one login window's handlers share; they all run on GTK's thread.
type linuxLogin struct {
	s                     *Session
	check                 bool
	window, view, manager uintptr
	failure               error
	closing               bool
	pending               int
	got                   []*http.Cookie
	cookieURIs            []string
	onAdded, onGot        uintptr
	onDelete, onPolicy    uintptr
	onLoad, onPermission  uintptr
	onMenu, onDownload    uintptr
	loaded                bool
}

// active is the one window of this helper process (purego callbacks cannot carry a Go pointer).
var active *linuxLogin

// The page loads from the site's login page; the window is 1024 x 780, as on Windows.
const loginWidth, loginHeight = 1024, 780

func (s *Session) login(check bool) error {
	runtime.LockOSThread() // GTK's thread: rimarcho's main thread, locked by Wails' init
	defer runtime.UnlockOSThread()
	if !check {
		// No keyring, no session to keep: say so before the player signs in.
		if err := keyringReady(s.dir); err != nil {
			return err
		}
	}
	if err := loadWebKit(); err != nil {
		return err
	}
	if !wk.gtkInitCheck(0, 0) {
		return helperFailure("no display for the login window", 0)
	}
	w := &linuxLogin{s: s, check: check, cookieURIs: []string{Site, "https://loverslab.com/"}}
	active = w
	w.onAdded = purego.NewCallback(func(source, result, _ uintptr) uintptr { active.added(source, result); return 0 })
	w.onGot = purego.NewCallback(func(source, result, _ uintptr) uintptr { active.cookies(source, result); return 0 })
	w.onDelete = purego.NewCallback(func(_, _, _ uintptr) uintptr { return active.close() })
	w.onPolicy = purego.NewCallback(func(_, decision, kind, _ uintptr) uintptr { return active.policy(decision, kind) })
	w.onLoad = purego.NewCallback(func(view, event, _ uintptr) uintptr { active.loadChanged(event); return 0 })
	w.onPermission = purego.NewCallback(func(_, request, _ uintptr) uintptr { wk.permissionDeny(request); return 1 })
	w.onMenu = purego.NewCallback(func(_, _, _, _, _ uintptr) uintptr { return 1 })
	w.onDownload = purego.NewCallback(func(_, download, _ uintptr) uintptr { wk.downloadCancel(download); return 0 })

	data := wk.dataManagerEphem()
	ctx := wk.contextNew(data)
	if ctx == 0 {
		return helperFailure("environment create failed", 0)
	}
	// WebKit's helper processes end with the context: one left running when this process
	// exits is orphaned and crashes (seen in the VM, 2026-12-08).
	defer shutDown(ctx, data)
	w.view = wk.viewNew(ctx)
	if w.view == 0 {
		return helperFailure("controller create failed", 0)
	}
	onSignalStack()
	settings := wk.viewSettings(w.view)
	wk.setDevExtras(settings, false)
	wk.setJSWindows(settings, false)
	wk.signalConnect(ctx, "download-started", w.onDownload, 0, 0, 0)
	wk.signalConnect(w.view, "decide-policy", w.onPolicy, 0, 0, 0)
	wk.signalConnect(w.view, "load-changed", w.onLoad, 0, 0, 0)
	wk.signalConnect(w.view, "permission-request", w.onPermission, 0, 0, 0)
	wk.signalConnect(w.view, "context-menu", w.onMenu, 0, 0, 0)
	w.manager = wk.cookieManager(ctx)
	if w.manager == 0 {
		return helperFailure("cookie manager not available", 0)
	}
	w.window = wk.windowNew(0) // GTK_WINDOW_TOPLEVEL
	if w.window == 0 {
		return helperFailure("window create failed", 0)
	}
	wk.windowSetTitle(w.window, s.title)
	wk.windowSetSize(w.window, loginWidth, loginHeight)
	wk.containerAdd(w.window, w.view)
	wk.signalConnect(w.window, "delete-event", w.onDelete, 0, 0, 0)
	w.restoreCookies()
	wk.widgetShowAll(w.window)
	writeHelperLog(s.dir, helperFailure("login window ready", 0))
	wk.gtkMain()
	active = nil
	return w.failure
}

// restoreCookies adds the session's cookies to the empty profile, then opens the login page.
func (w *linuxLogin) restoreCookies() {
	for _, v := range w.s.cookies {
		c := wk.soupNew(v.Name, v.Value, v.Domain, v.Path, -1)
		if c == 0 {
			continue
		}
		wk.soupSetSecure(c, true)
		wk.soupSetHTTPOnly(c, v.HttpOnly)
		wk.soupSetSameSite(c, int32(webViewSameSite(v.SameSite)))
		if !v.Expires.IsZero() {
			d := wk.dateFromUnix(v.Expires.Unix())
			wk.soupSetExpires(c, d)
			wk.dateUnref(d)
		}
		w.pending++
		wk.addCookie(w.manager, c, 0, w.onAdded, 0)
		wk.soupFree(c)
	}
	if w.pending == 0 {
		w.open()
	}
}

func (w *linuxLogin) added(source, result uintptr) {
	var gerr uintptr
	wk.addCookieFinish(source, result, uintptr(unsafe.Pointer(&gerr)))
	if gerr != 0 {
		wk.errorFree(gerr)
	}
	if w.pending--; w.pending == 0 {
		w.open()
	}
}

func (w *linuxLogin) open() {
	if !w.loaded && !w.closing {
		w.loaded = true
		wk.viewLoad(w.view, Site+"login/")
	}
}

// policy refuses new windows and any navigation blockedNavigation refuses (a frame may load
// the Cloudflare challenge; loadChanged keeps the page itself on the site).
func (w *linuxLogin) policy(decision, kind uintptr) uintptr {
	switch kind {
	case 0: // WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION
		uri := wk.requestURI(wk.actionRequest(wk.navAction(decision)))
		if blockedNavigation(uri, true) {
			wk.policyIgnore(decision)
			return 1
		}
	case 1: // WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION: popups are refused
		wk.policyIgnore(decision)
		return 1
	}
	return 0
}

// loadChanged stops a page that left the site (as a top-level Cloudflare page would).
func (w *linuxLogin) loadChanged(event uintptr) {
	if event > 2 { // STARTED, REDIRECTED, COMMITTED
		return
	}
	onSignalStack() // WebKit's helper processes have started: GLib's handlers exist now
	if uri := wk.viewURI(w.view); uri != "" && blockedNavigation(uri, false) {
		wk.viewStop(w.view)
	}
}

// close: a check window closes at once; a login window first reads its cookies.
func (w *linuxLogin) close() uintptr {
	if w.closing {
		return 1
	}
	w.closing = true
	if w.check {
		w.finish()
		return 1
	}
	w.next()
	return 1
}

// next asks for the cookies of the next site address, or saves them all.
func (w *linuxLogin) next() {
	if len(w.cookieURIs) == 0 {
		w.failure = w.s.capture(w.got)
		w.finish()
		return
	}
	uri := w.cookieURIs[0]
	w.cookieURIs = w.cookieURIs[1:]
	wk.getCookies(w.manager, uri, 0, w.onGot, 0)
}

func (w *linuxLogin) cookies(source, result uintptr) {
	var gerr uintptr
	list := wk.getCookiesFinish(source, result, uintptr(unsafe.Pointer(&gerr)))
	if gerr != 0 {
		wk.errorFree(gerr)
		w.failure = ErrSession
		w.finish()
		return
	}
	n := wk.listLength(list)
	for i := uint32(0); i < n; i++ {
		c := wk.listNth(list, i)
		if c == 0 {
			continue
		}
		v := &http.Cookie{
			Name:     wk.soupName(c),
			Value:    wk.soupValue(c),
			Domain:   wk.soupDomain(c),
			Path:     wk.soupPath(c),
			Secure:   wk.soupSecure(c),
			HttpOnly: wk.soupHTTPOnly(c),
			SameSite: cookieSameSite(wk.soupSameSite(c)),
		}
		if d := wk.soupExpires(c); d != 0 {
			v.Expires = time.Unix(wk.dateToUnix(d), 0).UTC()
		}
		wk.soupFree(c)
		w.got = mergeCookie(w.got, v)
	}
	if list != 0 {
		wk.listFree(list)
	}
	w.next()
}

func (w *linuxLogin) finish() {
	if w.view != 0 {
		wk.terminateWeb(w.view)
	}
	if w.window != 0 {
		wk.widgetDestroy(w.window)
		w.window = 0
	}
	wk.gtkMainQuit()
}

// shutDown releases the browser context and lets GLib finish tearing WebKit's helper
// processes down before the helper process exits.
func shutDown(ctx, data uintptr) {
	wk.objectUnref(ctx)
	wk.objectUnref(data)
	end := time.Now().Add(time.Second)
	for time.Now().Before(end) {
		if !wk.iterate(0, false) {
			time.Sleep(10 * time.Millisecond)
		}
	}
}

// onSignalStack moves every signal handler GTK, GLib or WebKitGTK installed onto Go's signal
// stack (SA_ONSTACK), SIGUSR1 aside, as the window does (gui/signals_linux.go, 16 §8.1
// "Signal handlers"): GLib before 2.74 handles SIGCHLD for WebKit's helper processes, and a
// handler without it can run past a goroutine's small stack.
func onSignalStack() {
	type kernelSigaction struct {
		handler  uintptr
		flags    uint64
		restorer uintptr
		mask     uint64
	}
	const saOnStack = 0x08000000
	for sig := 1; sig < 65; sig++ {
		if sig == int(syscall.SIGUSR1) || sig == int(syscall.SIGKILL) || sig == int(syscall.SIGSTOP) {
			continue // JavaScriptCore's garbage collector suspends threads with SIGUSR1
		}
		var a kernelSigaction
		if _, _, e := syscall.RawSyscall6(syscall.SYS_RT_SIGACTION, uintptr(sig), 0, uintptr(unsafe.Pointer(&a)), 8, 0, 0); e != 0 || a.handler <= 1 || a.flags&saOnStack != 0 {
			continue
		}
		a.flags |= saOnStack
		syscall.RawSyscall6(syscall.SYS_RT_SIGACTION, uintptr(sig), uintptr(unsafe.Pointer(&a)), 0, 8, 0, 0)
	}
}

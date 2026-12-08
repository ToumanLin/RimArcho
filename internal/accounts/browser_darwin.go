package accounts

// The macOS login window (11 §4): an AppKit window holding a WKWebView, in the helper process
// (`account-login-helper`, started from rimarcho or archo alike). AppKit and WebKit are system
// frameworks, called through purego's Objective-C runtime: RimArcho's packages never import "C"
// (17 §1, D7), so archo without cgo opens it too. As on Windows and Linux there is no script
// execution, message handler or inspector: the profile is non-persistent (kept in memory and
// gone with the process), the inspector stays off, new windows, downloads, file pickers and
// camera or microphone requests are refused, navigation stays on the site, and the cookies are
// read once, when the player closes the window.

import (
	"math"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func init() {
	// AppKit runs on the main thread only. The helper runs on the main goroutine (main calls
	// Helper first), which stays on the main thread when locked during initialisation.
	if len(os.Args) > 1 && os.Args[1] == "account-login-helper" {
		runtime.LockOSThread()
	}
}

type nsRect struct{ X, Y, W, H float64 }

var mac struct {
	once sync.Once
	err  error
	// NSString constants (Foundation)
	cookieName, cookieValue, cookieDomain, cookiePath, cookieSecure, cookieExpires, cookieSameSite, defaultMode objc.ID
	delegate                                                                                                    objc.Class
}

func msg(id objc.ID, sel string, args ...any) objc.ID {
	return id.Send(objc.RegisterName(sel), args...)
}

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func nsString(s string) objc.ID { return msg(class("NSString"), "stringWithUTF8String:", s) }

func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	return objc.Send[string](s, objc.RegisterName("UTF8String"))
}

// callBlock calls a block WebKit handed over (a decision handler) with one integer: its
// function is the block's invoke pointer, after isa, flags and reserved.
func callBlock(b objc.Block, arg uintptr) {
	if b == 0 {
		return
	}
	invoke := *(*uintptr)(unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&b)), 16))
	purego.SyscallN(invoke, uintptr(b), arg)
}

// loadAppKit opens AppKit and WebKit and registers the window's delegate class.
func loadAppKit() error {
	mac.once.Do(func() {
		var foundation uintptr
		for _, path := range []string{
			"/System/Library/Frameworks/Foundation.framework/Foundation",
			"/System/Library/Frameworks/AppKit.framework/AppKit",
			"/System/Library/Frameworks/WebKit.framework/WebKit",
		} {
			h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil {
				mac.err = helperFailure("WebKit not available", 0)
				return
			}
			if foundation == 0 {
				foundation = h
			}
		}
		constant := func(name string) objc.ID {
			p, err := purego.Dlsym(foundation, name)
			if err != nil || p == 0 {
				mac.err = helperFailure("WebKit not available", 0)
				return 0
			}
			return **(**objc.ID)(unsafe.Pointer(&p))
		}
		mac.cookieName = constant("NSHTTPCookieName")
		mac.cookieValue = constant("NSHTTPCookieValue")
		mac.cookieDomain = constant("NSHTTPCookieDomain")
		mac.cookiePath = constant("NSHTTPCookiePath")
		mac.cookieSecure = constant("NSHTTPCookieSecure")
		mac.cookieExpires = constant("NSHTTPCookieExpires")
		mac.cookieSameSite = constant("NSHTTPCookieSameSitePolicy")
		mac.defaultMode = constant("NSDefaultRunLoopMode")
		if mac.err != nil {
			return
		}
		c, err := objc.RegisterClass("RimArchoLoginDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: objc.RegisterName("webView:decidePolicyForNavigationAction:decisionHandler:"), Fn: navigationAction},
			{Cmd: objc.RegisterName("webView:decidePolicyForNavigationResponse:decisionHandler:"), Fn: navigationResponse},
			{Cmd: objc.RegisterName("webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:"), Fn: newWindow},
			{Cmd: objc.RegisterName("webView:requestMediaCapturePermissionForOrigin:initiatedByFrame:type:decisionHandler:"), Fn: mediaPermission},
			{Cmd: objc.RegisterName("windowShouldClose:"), Fn: windowShouldClose},
		})
		if err != nil {
			mac.err = helperFailure("window create failed", 0)
			return
		}
		mac.delegate = c
	})
	return mac.err
}

// macLogin is the state the window's delegate methods share; they all run on the main thread.
type macLogin struct {
	s       *Session
	check   bool
	window  objc.ID
	view    objc.ID
	store   objc.ID // the web view's cookie store
	failure error
	closing bool
	done    bool
	refused int // navigations refused (tests)
}

// loginTick, when set (tests), runs on every turn of the window's loop.
var loginTick func(w *macLogin)

// activeMac is the one window of this helper process (delegate methods cannot carry a Go pointer).
var activeMac *macLogin

// The page loads from the site's login page; the window is 1024 x 780, as on Windows.
const loginWidth, loginHeight = 1024, 780

// WebKit's and AppKit's enumerations the window uses.
const (
	policyCancel, policyAllow  = 0, 1 // WKNavigationActionPolicy, WKNavigationResponsePolicy
	permissionDeny             = 2    // WKPermissionDecisionDeny
	styleTitledClosableResizes = 1 | 2 | 4 | 8
	backingBuffered            = 2
)

func (s *Session) login(check bool) error {
	if !check {
		// No keychain, no session to keep: say so before the player signs in.
		if err := keyringReady(s.dir); err != nil {
			return err
		}
	}
	if err := loadAppKit(); err != nil {
		return err
	}
	pool := msg(msg(class("NSAutoreleasePool"), "alloc"), "init")
	defer msg(pool, "drain")
	app := msg(class("NSApplication"), "sharedApplication")
	if app == 0 {
		return helperFailure("no display for the login window", 0)
	}
	msg(app, "setActivationPolicy:", 0) // regular: a Dock icon and a window that takes the keyboard
	editMenu(app)
	msg(app, "finishLaunching")

	w := &macLogin{s: s, check: check}
	activeMac = w
	defer func() { activeMac = nil }()
	config := msg(msg(class("WKWebViewConfiguration"), "alloc"), "init")
	defer msg(config, "release")
	data := msg(class("WKWebsiteDataStore"), "nonPersistentDataStore")
	msg(config, "setWebsiteDataStore:", data)
	msg(msg(config, "preferences"), "setJavaScriptCanOpenWindowsAutomatically:", false)
	frame := nsRect{0, 0, loginWidth, loginHeight}
	w.view = msg(msg(class("WKWebView"), "alloc"), "initWithFrame:configuration:", frame, config)
	if w.view == 0 {
		return helperFailure("controller create failed", 0)
	}
	defer msg(w.view, "release")
	if objc.Send[bool](w.view, objc.RegisterName("respondsToSelector:"), objc.RegisterName("setInspectable:")) {
		msg(w.view, "setInspectable:", false)
	}
	delegate := msg(msg(objc.ID(mac.delegate), "alloc"), "init")
	defer msg(delegate, "release")
	msg(w.view, "setNavigationDelegate:", delegate)
	msg(w.view, "setUIDelegate:", delegate)
	w.store = msg(data, "httpCookieStore")

	w.window = msg(msg(class("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:", frame, uint64(styleTitledClosableResizes), uint64(backingBuffered), false)
	if w.window == 0 {
		return helperFailure("window create failed", 0)
	}
	defer msg(w.window, "release")
	msg(w.window, "setReleasedWhenClosed:", false)
	msg(w.window, "setTitle:", nsString(s.title))
	msg(w.window, "setContentView:", w.view)
	msg(w.window, "setDelegate:", delegate)
	msg(w.window, "center")
	w.restoreCookies()
	msg(w.window, "makeKeyAndOrderFront:", objc.ID(0))
	msg(app, "activateIgnoringOtherApps:", true)
	writeHelperLog(s.dir, helperFailure("login window ready", 0))

	for !w.done {
		inner := msg(msg(class("NSAutoreleasePool"), "alloc"), "init")
		until := msg(class("NSDate"), "dateWithTimeIntervalSinceNow:", 0.25)
		if ev := msg(app, "nextEventMatchingMask:untilDate:inMode:dequeue:", uint64(math.MaxUint64), until, mac.defaultMode, true); ev != 0 {
			msg(app, "sendEvent:", ev)
		}
		msg(app, "updateWindows")
		if loginTick != nil {
			loginTick(w)
		}
		msg(inner, "drain")
	}
	msg(w.view, "stopLoading")
	msg(w.window, "orderOut:", objc.ID(0))
	return w.failure
}

// editMenu gives the window the standard Edit menu, so ⌘C, ⌘V, ⌘X and ⌘A work in the page's
// fields (a password pasted from a password manager), and ⌘W closes the window.
func editMenu(app objc.ID) {
	item := func(menu objc.ID, title, action, key string) {
		msg(menu, "addItem:", msg(msg(msg(class("NSMenuItem"), "alloc"), "initWithTitle:action:keyEquivalent:", nsString(title), objc.RegisterName(action), nsString(key)), "autorelease"))
	}
	submenu := func(bar objc.ID, title string) objc.ID {
		m := msg(msg(msg(class("NSMenu"), "alloc"), "initWithTitle:", nsString(title)), "autorelease")
		top := msg(msg(msg(class("NSMenuItem"), "alloc"), "init"), "autorelease")
		msg(top, "setSubmenu:", m)
		msg(bar, "addItem:", top)
		return m
	}
	bar := msg(msg(msg(class("NSMenu"), "alloc"), "init"), "autorelease")
	item(submenu(bar, "RimArcho"), "Close", "performClose:", "w")
	edit := submenu(bar, "Edit")
	item(edit, "Undo", "undo:", "z")
	item(edit, "Cut", "cut:", "x")
	item(edit, "Copy", "copy:", "c")
	item(edit, "Paste", "paste:", "v")
	item(edit, "Select All", "selectAll:", "a")
	msg(app, "setMainMenu:", bar)
}

// restoreCookies adds the session's cookies to the empty profile, then opens the login page.
func (w *macLogin) restoreCookies() {
	pending := 0
	var done objc.Block
	done = objc.NewBlock(func(objc.Block) {
		if pending--; pending == 0 {
			done.Release()
			w.open()
		}
	})
	for _, v := range w.s.cookies {
		props := msg(class("NSMutableDictionary"), "dictionary")
		set := func(key objc.ID, value objc.ID) { msg(props, "setObject:forKey:", value, key) }
		set(mac.cookieName, nsString(v.Name))
		set(mac.cookieValue, nsString(v.Value))
		set(mac.cookieDomain, nsString(v.Domain))
		set(mac.cookiePath, nsString(v.Path))
		set(mac.cookieSecure, nsString("TRUE"))
		if v.HttpOnly {
			set(nsString("HttpOnly"), nsString("TRUE"))
		}
		switch v.SameSite {
		case http.SameSiteStrictMode:
			set(mac.cookieSameSite, nsString("strict"))
		case http.SameSiteNoneMode:
		default:
			set(mac.cookieSameSite, nsString("lax"))
		}
		if !v.Expires.IsZero() {
			set(mac.cookieExpires, msg(class("NSDate"), "dateWithTimeIntervalSince1970:", float64(v.Expires.Unix())))
		}
		c := msg(class("NSHTTPCookie"), "cookieWithProperties:", props)
		if c == 0 {
			continue
		}
		pending++
		msg(w.store, "setCookie:completionHandler:", c, done)
	}
	if pending == 0 {
		done.Release()
		w.open()
	}
}

func (w *macLogin) open() {
	if !w.closing {
		url := msg(class("NSURL"), "URLWithString:", nsString(Site+"login/"))
		msg(w.view, "loadRequest:", msg(class("NSURLRequest"), "requestWithURL:", url))
	}
}

// navigationAction refuses new windows (no target frame), downloads and any navigation
// blockedNavigation refuses; a frame may load the Cloudflare challenge, the page itself only the site.
func navigationAction(_ objc.ID, _ objc.SEL, _, action objc.ID, handler objc.Block) {
	target := msg(action, "targetFrame")
	url := goString(msg(msg(msg(action, "request"), "URL"), "absoluteString"))
	main := target != 0 && objc.Send[bool](target, objc.RegisterName("isMainFrame"))
	if target == 0 || blockedNavigation(url, !main) {
		if activeMac != nil {
			activeMac.refused++
		}
		callBlock(handler, policyCancel)
		return
	}
	callBlock(handler, policyAllow)
}

// navigationResponse refuses a response the view cannot show: it would be a download.
func navigationResponse(_ objc.ID, _ objc.SEL, _, response objc.ID, handler objc.Block) {
	if !objc.Send[bool](response, objc.RegisterName("canShowMIMEType")) {
		callBlock(handler, policyCancel)
		return
	}
	callBlock(handler, policyAllow)
}

// newWindow refuses popups: no web view, no window.
func newWindow(_ objc.ID, _ objc.SEL, _, _, _, _ objc.ID) objc.ID { return 0 }

// mediaPermission refuses camera and microphone.
func mediaPermission(_ objc.ID, _ objc.SEL, _, _, _ objc.ID, _ int, handler objc.Block) {
	callBlock(handler, permissionDeny)
}

// windowShouldClose: a check window closes at once; a login window first reads its cookies.
func windowShouldClose(_ objc.ID, _ objc.SEL, _ objc.ID) bool {
	w := activeMac
	if w == nil {
		return true
	}
	if w.closing {
		return false
	}
	w.closing = true
	if w.check {
		w.done = true
		return false
	}
	var got objc.Block
	got = objc.NewBlock(func(_ objc.Block, cookies objc.ID) {
		defer got.Release()
		w.failure = w.s.capture(w.cookies(cookies))
		w.done = true
	})
	msg(w.store, "getAllCookies:", got)
	return false
}

// cookies converts the site's cookies (NSArray of NSHTTPCookie); other sites' stay out.
func (w *macLogin) cookies(list objc.ID) []*http.Cookie {
	var out []*http.Cookie
	n := int(msg(list, "count"))
	for i := 0; i < n; i++ {
		c := msg(list, "objectAtIndex:", uint64(i))
		domain := goString(msg(c, "domain"))
		if !cookieDomain(domain) {
			continue
		}
		v := &http.Cookie{
			Name:     goString(msg(c, "name")),
			Value:    goString(msg(c, "value")),
			Domain:   domain,
			Path:     goString(msg(c, "path")),
			Secure:   objc.Send[bool](c, objc.RegisterName("isSecure")),
			HttpOnly: objc.Send[bool](c, objc.RegisterName("isHTTPOnly")),
		}
		switch strings.ToLower(goString(msg(c, "sameSitePolicy"))) {
		case "lax":
			v.SameSite = http.SameSiteLaxMode
		case "strict":
			v.SameSite = http.SameSiteStrictMode
		}
		if d := msg(c, "expiresDate"); d != 0 {
			v.Expires = time.Unix(int64(objc.Send[float64](d, objc.RegisterName("timeIntervalSince1970"))), 0).UTC()
		}
		out = mergeCookie(out, v)
	}
	return out
}

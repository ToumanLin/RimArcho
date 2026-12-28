//go:build cgo

package gui

import (
	"os"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Two WebKitGTK settings Wails leaves wrong on Linux (16 §8.5, §2.14), set through purego
// as sidebuttons_linux.go does:
//
//   - Developer extras. Release builds run Wails without its `production` tag, so Wails
//     turns WebKit's developer extras on and a text field's menu offers Inspect Element.
//     RimArcho turns them off again once the page runs; RIMARCHO_DEVTOOLS_PORT (testing
//     only, 17 §4) keeps them.
//   - The desktop's dark style. GNOME keeps it in org.gnome.desktop.interface color-scheme,
//     which GTK 3 and WebKitGTK do not read, so `prefers-color-scheme` stayed light. RimArcho
//     reads it from the desktop portal (org.freedesktop.appearance color-scheme) and sets
//     GTK's gtk-application-prefer-dark-theme, which WebKitGTK maps to the media query, at
//     the start and whenever the desktop changes it.

var webkit struct {
	once sync.Once
	err  error

	webViewGetSettings func(webView uintptr) uintptr
	setDeveloperExtras func(settings uintptr, on int32)
	settingsGetDefault func() uintptr
	valueInit          func(value *gValue, gtype uintptr) uintptr
	valueSetBoolean    func(value *gValue, on int32)
	valueGetBoolean    func(value *gValue) int32
	valueUnset         func(value *gValue)
	objectSetProperty  func(object uintptr, name string, value *gValue)
	objectGetProperty  func(object uintptr, name string, value *gValue)
	widgetGetWindow    func(widget uintptr) uintptr
	widgetSetTooltip   func(widget uintptr, has int32)
	objectRef          func(object uintptr) uintptr
	eventNew           func(kind int32) *gdkGrabBroken
	mainDoEvent        func(event *gdkGrabBroken)
	eventFree          func(event *gdkGrabBroken)

	preferDark struct {
		read     bool
		original bool // the value before RimArcho changed it: a desktop with no preference
	}
}

// gValue is GLib's GValue: a GType and two 8-byte data words.
type gValue struct {
	gtype uintptr
	data  [2]uint64
}

const gTypeBoolean = 5 << 2 // G_TYPE_BOOLEAN

func loadWebKit() error {
	webkit.once.Do(func() {
		bind := func(fn any, name string) {
			if webkit.err != nil {
				return
			}
			sym, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
			if err != nil {
				webkit.err = err
				return
			}
			purego.RegisterFunc(fn, sym)
		}
		bind(&webkit.webViewGetSettings, "webkit_web_view_get_settings")
		bind(&webkit.setDeveloperExtras, "webkit_settings_set_enable_developer_extras")
		bind(&webkit.settingsGetDefault, "gtk_settings_get_default")
		bind(&webkit.valueInit, "g_value_init")
		bind(&webkit.valueSetBoolean, "g_value_set_boolean")
		bind(&webkit.valueGetBoolean, "g_value_get_boolean")
		bind(&webkit.valueUnset, "g_value_unset")
		bind(&webkit.objectSetProperty, "g_object_set_property")
		bind(&webkit.objectGetProperty, "g_object_get_property")
		bind(&webkit.widgetGetWindow, "gtk_widget_get_window")
		bind(&webkit.widgetSetTooltip, "gtk_widget_set_has_tooltip")
		bind(&webkit.objectRef, "g_object_ref")
		bind(&webkit.eventNew, "gdk_event_new")
		bind(&webkit.mainDoEvent, "gtk_main_do_event")
		bind(&webkit.eventFree, "gdk_event_free")
	})
	return webkit.err
}

// noDeveloperExtras turns WebKit's developer extras off once the page runs (Wails turned
// them on when it made the web view). Testing windows (RIMARCHO_DEVTOOLS_PORT) keep them.
func noDeveloperExtras(win *application.WebviewWindow) {
	if os.Getenv("RIMARCHO_DEVTOOLS_PORT") != "" {
		return
	}
	var once sync.Once
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		once.Do(func() {
			application.InvokeAsync(func() {
				err := loadGTK()
				if err == nil {
					err = loadWebKit()
				}
				if err == nil {
					if wv := findWebView(uintptr(win.NativeWindow())); wv != 0 {
						webkit.setDeveloperExtras(webkit.webViewGetSettings(wv), 0)
					}
				}
				if err != nil {
					application.Get().Logger.Warn("developer extras", "error", err)
				}
			})
		})
	})
}

// Portal color-scheme values (org.freedesktop.appearance).
const (
	schemeNone  = 0
	schemeDark  = 1
	schemeLight = 2
)

// preferDarkFor is GTK's gtk-application-prefer-dark-theme for a portal color-scheme;
// original is the value before RimArcho set it, kept when the desktop has no preference.
func preferDarkFor(scheme uint32, original bool) bool {
	switch scheme {
	case schemeDark:
		return true
	case schemeLight:
		return false
	}
	return original
}

// followDesktopScheme sets GTK's dark preference from the desktop's color-scheme now (call
// before the page loads) and on every change. Without a portal nothing changes.
func followDesktopScheme() {
	defer application.InvokeSync(setPreferDark) // the theme set in RimArcho counts without a portal too
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return
	}
	if scheme, ok := readScheme(conn); ok {
		application.InvokeSync(func() { linuxFrame.scheme = scheme })
	}
	if conn.AddMatchSignal(dbus.WithMatchInterface("org.freedesktop.portal.Settings"), dbus.WithMatchMember("SettingChanged")) != nil {
		conn.Close()
		return
	}
	ch := make(chan *dbus.Signal, 8)
	conn.Signal(ch)
	go func() {
		for s := range ch {
			if scheme, ok := changedScheme(s.Body); ok {
				application.InvokeAsync(func() { linuxFrame.scheme = scheme; setPreferDark() })
			}
		}
	}()
}

// readScheme asks the desktop portal for org.freedesktop.appearance color-scheme.
func readScheme(conn *dbus.Conn) (uint32, bool) {
	var v dbus.Variant
	obj := conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
	if obj.Call("org.freedesktop.portal.Settings.ReadOne", 0, "org.freedesktop.appearance", "color-scheme").Store(&v) != nil {
		// portals before version 2 have only Read, which wraps the value in a second variant
		if obj.Call("org.freedesktop.portal.Settings.Read", 0, "org.freedesktop.appearance", "color-scheme").Store(&v) != nil {
			return 0, false
		}
	}
	return schemeValue(v)
}

// changedScheme reads a SettingChanged signal's body (namespace, key, value).
func changedScheme(body []any) (uint32, bool) {
	if len(body) < 3 || body[0] != "org.freedesktop.appearance" || body[1] != "color-scheme" {
		return 0, false
	}
	v, ok := body[2].(dbus.Variant)
	if !ok {
		return 0, false
	}
	return schemeValue(v)
}

func schemeValue(v dbus.Variant) (uint32, bool) {
	for range 2 {
		switch x := v.Value().(type) {
		case uint32:
			return x, true
		case dbus.Variant:
			v = x
		default:
			return 0, false
		}
	}
	return 0, false
}

// setPreferDark sets gtk-application-prefer-dark-theme for linuxFrame: GTK draws the title
// bar by it, and WebKitGTK answers prefers-color-scheme with it. GTK's main thread only.
func setPreferDark() {
	if loadWebKit() != nil {
		return
	}
	settings := webkit.settingsGetDefault()
	if settings == 0 {
		return
	}
	const name = "gtk-application-prefer-dark-theme"
	var v gValue
	webkit.valueInit(&v, gTypeBoolean)
	defer webkit.valueUnset(&v)
	if !webkit.preferDark.read {
		webkit.objectGetProperty(settings, name, &v)
		webkit.preferDark.read, webkit.preferDark.original = true, webkit.valueGetBoolean(&v) != 0
	}
	on := int32(0)
	if frameDark(linuxFrame.theme, linuxFrame.scheme, webkit.preferDark.original) {
		on = 1
	}
	webkit.valueSetBoolean(&v, on)
	webkit.objectSetProperty(settings, name, &v)
}

// The page's title tooltips are GTK tooltips that WebKitGTK shows and hides as the pointer
// moves, so one stayed drawn after alt+tab (over the other window) or after the page under
// a still pointer changed screens. GTK hides its tooltip on a grab-broken event (as on a key
// or button press), so RimArcho hands GTK one for the web view: when the window loses focus
// and when the page changes screen (API.HideTooltip). GTK would ask the web view again and
// draw the same tooltip anew: alt+tab's own grab sends a leave and an enter after the focus is
// gone. So the web view first says it has none; WebKitGTK says it has one again as soon as the
// pointer comes onto something else with a title.

// gdkGrabBroken is GdkEventGrabBroken; gdk_event_new allocates the whole GdkEvent union.
type gdkGrabBroken struct {
	kind       int32
	window     uintptr
	sendEvent  int8
	keyboard   int32
	implicit   int32
	grabWindow uintptr
}

const gdkGrabBrokenEvent = 35 // GDK_GRAB_BROKEN

// hideTooltips wires the tooltip hiding to the window. GTK's main thread runs it.
func hideTooltips(win *application.WebviewWindow) {
	hide := func() {
		application.InvokeAsync(func() {
			if loadGTK() != nil || loadWebKit() != nil {
				return
			}
			wv := findWebView(uintptr(win.NativeWindow()))
			if wv == 0 {
				return
			}
			gdkWindow := webkit.widgetGetWindow(wv)
			if gdkWindow == 0 {
				return
			}
			webkit.widgetSetTooltip(wv, 0)
			ev := webkit.eventNew(gdkGrabBrokenEvent)
			if ev == nil {
				return
			}
			ev.window = webkit.objectRef(gdkWindow) // gdk_event_free unrefs it
			ev.sendEvent = 1
			webkit.mainDoEvent(ev)
			webkit.eventFree(ev)
		})
	}
	tooltipHide = hide
	win.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { hide() })
}

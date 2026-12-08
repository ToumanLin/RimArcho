//go:build windows || cgo

package gui

// GDK 3 event types and the X11 numbers of the mouse side buttons (16 §3.1 rule 11).
// Wayland's BTN_SIDE and BTN_EXTRA reach GTK as the same 8 and 9.
const (
	gdkButtonPress   = 4 // GDK_BUTTON_PRESS
	gdkButtonBack    = 8
	gdkButtonForward = 9
)

// sideStep reads a GTK button event on the Linux window's web view (sidebuttons_linux.go).
// Buttons 8 and 9 are always swallowed, so WebKitGTK never hands them to the page, where
// they arrive as `button` 0 (a left button to the page's own handlers) with no way to tell
// back from forward. Only the first press moves: GTK follows a quick second press with a
// GDK_2BUTTON_PRESS, which must not take another step. Other buttons pass through.
func sideStep(eventType, button uint32) (step int, swallow bool) {
	switch button {
	case gdkButtonBack:
		step = -1
	case gdkButtonForward:
		step = 1
	default:
		return 0, false
	}
	if eventType != gdkButtonPress {
		step = 0
	}
	return step, true
}

// AppKit event types and button numbers of the mouse side buttons on macOS (NSEvent
// buttonNumber: 0 left, 1 right, 2 middle, 3 back, 4 forward).
const (
	nsOtherMouseDown = 25 // NSEventTypeOtherMouseDown
	nsOtherMouseUp   = 26 // NSEventTypeOtherMouseUp
	nsButtonBack     = 3
	nsButtonForward  = 4
)

// macSideStep reads an AppKit mouse event on the macOS window (sidebuttons_darwin.go): back
// and forward are swallowed, press and release, so WKWebView never hands them to the page,
// and each press takes one step (AppKit sends one press per click, with a click count).
// Other buttons and events pass through.
func macSideStep(eventType uint64, button int64) (step int, swallow bool) {
	if eventType != nsOtherMouseDown && eventType != nsOtherMouseUp {
		return 0, false
	}
	switch button {
	case nsButtonBack:
		step = -1
	case nsButtonForward:
		step = 1
	default:
		return 0, false
	}
	if eventType != nsOtherMouseDown {
		step = 0
	}
	return step, true
}

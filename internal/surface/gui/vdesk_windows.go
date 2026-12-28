//go:build windows

package gui

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"golang.org/x/sys/windows"
)

// WebView2's popup lets clicks through (16 §8.2 "Other virtual desktops").
//
// Under composition hosting the WebView2 browser process opens a top-level window of its own
// (class Chrome_WidgetWin_1; layered, no redirection bitmap, tool window; no owner) with the
// window's size and position, just below it. Windows cloaks a window on the virtual desktops
// it is not on, but a tool window with no owner belongs to no desktop and is never cloaked:
// on every other desktop that invisible popup lay on the wallpaper and took its clicks
// (issue #29). RimArcho adds WS_EX_TRANSPARENT to it, so hit testing passes through it on
// every desktop. On RimArcho's own desktop nothing changes: the window above it takes the
// input, as before. It is done when the runtime is ready and again on each activation, in
// case the browser process was restarted with a new popup.
//
// Two RimArcho windows on one data folder share one browser process, a child of the first only,
// so the process is told by the data folder on its command line, not by its parent (#29 again,
// 2026-12-27: the second window's popup kept its clicks).

var (
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procGetWindow                = user32.NewProc("GetWindow")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procGetWindowLongPtrW        = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW        = user32.NewProc("SetWindowLongPtrW")
)

const (
	gwOwner    = 4
	gwlExStyle = -20

	wsExTransparent         = 0x00000020
	wsExToolWindow          = 0x00000080
	wsExLayered             = 0x00080000
	wsExNoRedirectionBitmap = 0x00200000

	webviewPopupClass = "Chrome_WidgetWin_1"
	// webviewPopupStyle is the popup's signature. Chromium's real popups (a <select> list,
	// a tooltip) are smaller than the window, which the rectangle test also rules out.
	webviewPopupStyle = wsExLayered | wsExNoRedirectionBitmap | wsExToolWindow
)

type rect struct{ left, top, right, bottom int32 }

// popupWindow is an unowned top-level window of webviewPopupClass.
type popupWindow struct {
	hwnd uintptr
	pid  uint32
	ex   uintptr
	r    rect
}

// webviewPopup says whether w is WebView2's popup for the window at main, in a WebView2
// browser of RimArcho's data folder.
func webviewPopup(w popupWindow, main rect, browsers map[uint32]bool) bool {
	return browsers[w.pid] && w.ex&webviewPopupStyle == webviewPopupStyle && w.r == main
}

// followDesktops wires passThroughWebviewPopup to the window's events. data is WebView2's data
// folder.
func followDesktops(win *application.WebviewWindow, data string) {
	fix := func(*application.WindowEvent) {
		application.InvokeAsync(func() { passThroughWebviewPopup(uintptr(win.NativeWindow()), data) })
	}
	win.OnWindowEvent(events.Common.WindowRuntimeReady, fix)
	win.OnWindowEvent(events.Windows.WindowActive, fix)
}

// The EnumWindows callback is made once: Windows has room for a limited number of them.
var (
	popupsFound []popupWindow
	popupOurs   = map[uint32]bool{}
	popupClass  = make([]uint16, 64)
	popupEnum   = syscall.NewCallback(func(h, _ uintptr) uintptr {
		if owner, _, _ := procGetWindow.Call(h, gwOwner); owner != 0 {
			return 1
		}
		n, _, _ := procGetClassNameW.Call(h, uintptr(unsafe.Pointer(&popupClass[0])), uintptr(len(popupClass)))
		if windows.UTF16ToString(popupClass[:n]) != webviewPopupClass {
			return 1
		}
		w := popupWindow{hwnd: h, ex: exStyle(h)}
		procGetWindowThreadProcessID.Call(h, uintptr(unsafe.Pointer(&w.pid)))
		procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&w.r)))
		popupsFound = append(popupsFound, w)
		return 1
	})
)

func exStyle(h uintptr) uintptr {
	index := gwlExStyle // a variable: a negative constant does not convert to uintptr
	ex, _, _ := procGetWindowLongPtrW.Call(h, uintptr(index))
	return ex
}

// passThroughWebviewPopup makes WebView2's popup for main transparent to the mouse and
// returns how many windows it changed. It runs on the UI thread, which keeps popupsFound
// and popupOurs to one caller at a time.
func passThroughWebviewPopup(main uintptr, data string) int {
	if main == 0 {
		return 0
	}
	var mainRect rect
	if ok, _, _ := procGetWindowRect.Call(main, uintptr(unsafe.Pointer(&mainRect))); ok == 0 {
		return 0
	}
	popupsFound = popupsFound[:0]
	procEnumWindows.Call(popupEnum, 0)
	// Browsers and Electron apps have such windows too. A process is asked only once, and only
	// for a window that has the popup's look.
	for _, w := range popupsFound {
		if _, known := popupOurs[w.pid]; !known && w.ex&webviewPopupStyle == webviewPopupStyle {
			popupOurs[w.pid] = webviewBrowserOf(commandLine(w.pid), data)
		}
	}
	changed := 0
	for _, w := range popupsFound {
		if webviewPopup(w, mainRect, popupOurs) && w.ex&wsExTransparent == 0 {
			index := gwlExStyle
			procSetWindowLongPtrW.Call(w.hwnd, uintptr(index), w.ex|wsExTransparent)
			changed++
		}
	}
	return changed
}

// webviewBrowserOf says whether cmd is a WebView2 process that keeps its data in the folder data
// (WebView2 adds a folder of its own, EBWebView).
func webviewBrowserOf(cmd, data string) bool {
	cmd = strings.ToLower(cmd)
	_, dir, ok := strings.Cut(cmd, "--user-data-dir=")
	if !ok || data == "" || !strings.Contains(cmd, "msedgewebview2.exe") {
		return false
	}
	rest, ok := strings.CutPrefix(strings.TrimPrefix(dir, `"`), strings.ToLower(filepath.Clean(data)))
	return ok && (rest == "" || strings.ContainsAny(rest[:1], `\" `))
}

// commandLine is a process's command line, "" when Windows does not give it.
func commandLine(pid uint32) string {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(p)
	buf := make([]uint64, 8192) // a UNICODE_STRING, then its text: at most 64 KB
	if err := windows.NtQueryInformationProcess(p, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), uint32(len(buf)*8), nil); err != nil {
		return ""
	}
	return (*windows.NTUnicodeString)(unsafe.Pointer(&buf[0])).String()
}

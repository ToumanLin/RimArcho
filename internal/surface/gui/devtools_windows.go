//go:build windows || cgo

package gui

import (
	"log"
	"os"
	"reflect"
	"sync"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"golang.org/x/sys/windows"
)

// Release builds run Wails without its `production` tag, so Wails turns WebView2's DevTools
// on for every web view (webview_window_windows_devtools.go). Text fields keep WebView2's own
// menu for cut, copy and paste (nativemenu.js), and with DevTools on that menu also offers
// Inspect. Wails turns WebView2's browser keys off, so F12 and ctrl+shift+i open nothing.
//
// Turning AreDevToolsEnabled off once the page runs is not enough: WebView2 reads it on the
// next navigation, and the page never navigates again (1.1.11 VM round, Bug 1). So the
// window also trims the menu each time WebView2 builds it (ICoreWebView2_11
// ContextMenuRequested) to its editing items: undo, redo, cut, copy, paste, select all. Both are done
// again for a web view rebuilt after a failure. RIMARCHO_DEVTOOLS_PORT (testing only,
// 17 §4) keeps DevTools, as noDeveloperExtras does on Linux (webkit_linux.go).

// webviewSettings is the part of WebView2's ICoreWebView2Settings that noDevTools changes.
type webviewSettings interface {
	PutAreDevToolsEnabled(bool) error
	Release() uint32
}

// noDevTools switches DevTools off and filters the menu whenever the page's runtime is
// ready, unless the window is a testing window.
func noDevTools(w *application.WebviewWindow) {
	if devToolsWanted() {
		return
	}
	var menu menuFilter
	w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		application.InvokeAsync(func() {
			if err := closeDevTools(settingsOf(w)); err != nil {
				log.Printf("DevTools: %v", err)
			}
			if err := menu.attach(webviewOf(w)); err != nil {
				log.Printf("DevTools: menu filter: %v", err)
			}
		})
	})
}

// devToolsWanted: a test script drives this window over the DevTools protocol (17 §4).
func devToolsWanted() bool { return os.Getenv("RIMARCHO_DEVTOOLS_PORT") != "" }

// closeDevTools turns DevTools off; without settings (another Wails layout) it does nothing.
func closeDevTools(s webviewSettings) error {
	if s == nil {
		return nil
	}
	defer s.Release()
	return s.PutAreDevToolsEnabled(false)
}

// settingsOf is the window's ICoreWebView2Settings, from Wails' *edge.Chromium GetSettings,
// once the web view exists; nil with another Wails layout.
func settingsOf(w any) webviewSettings {
	if !wailsField(w, "chromium", "webview").IsValid() {
		return nil
	}
	v := wailsField(w, "chromium")
	get := reflect.NewAt(v.Type().Elem(), v.UnsafePointer()).MethodByName("GetSettings")
	if !get.IsValid() || get.Type().NumIn() != 0 || get.Type().NumOut() != 2 {
		return nil
	}
	out := get.Call(nil)
	if !out[1].IsNil() || out[0].Kind() != reflect.Pointer || out[0].IsNil() {
		return nil
	}
	s, _ := out[0].Interface().(webviewSettings)
	return s
}

// keptMenuItems are WebView2's names of the menu items a player's window shows: the editing
// items of a text field. The rest (Inspect, Edge's "Import passwords", emoji, writing
// direction, More tools) point at browser features RimArcho has no use for (V3 VM round
// 2026-12-14); Wails already turns password autosave and autofill off, yet WebView2 still
// offers the import.
var keptMenuItems = map[string]bool{"undo": true, "redo": true, "cut": true, "copy": true, "paste": true, "selectAll": true}

// menuItem is one item of WebView2's context menu: its name and kind
// (COREWEBVIEW2_CONTEXT_MENU_ITEM_KIND).
type menuItem struct {
	name string
	kind uint32
}

const menuSeparator = 3 // COREWEBVIEW2_CONTEXT_MENU_ITEM_KIND_SEPARATOR

// menuRemovals is the indexes, highest first, of the items to take out of a menu: those not
// kept, and the separators that would then start or end the menu or follow another separator.
func menuRemovals(items []menuItem) []int {
	var kept []int
	for i, it := range items {
		if it.kind != menuSeparator && !keptMenuItems[it.name] {
			continue
		}
		if it.kind == menuSeparator && (len(kept) == 0 || items[kept[len(kept)-1]].kind == menuSeparator) {
			continue
		}
		kept = append(kept, i)
	}
	for len(kept) > 0 && items[kept[len(kept)-1]].kind == menuSeparator {
		kept = kept[:len(kept)-1]
	}
	var out []int
	for i, k := len(items)-1, len(kept)-1; i >= 0; i-- {
		if k >= 0 && kept[k] == i {
			k--
			continue
		}
		out = append(out, i)
	}
	return out
}

// COM pieces of the menu filter. Slots count from the start of each vtable.
var iidWebView2_11 = syscall.GUID{Data1: 0x0be78e56, Data2: 0xc193, Data3: 0x4051, Data4: [8]byte{0xb9, 0x43, 0x23, 0xb4, 0x60, 0xc0, 0x8b, 0xdb}}

const (
	// add_ContextMenuRequested: IUnknown (3), ICoreWebView2 (58) and _2 … _10 (7, 5, 4, 2, 1,
	// 1, 7, 9, 2), then _11's CallDevToolsProtocolMethodForSession (1).
	slotAddContextMenuRequested    = 3 + 58 + 7 + 5 + 4 + 2 + 1 + 1 + 7 + 9 + 2 + 1
	slotRemoveContextMenuRequested = slotAddContextMenuRequested + 1
	slotArgsMenuItems              = 3 // ICoreWebView2ContextMenuRequestedEventArgs.get_MenuItems
	slotItemsCount                 = 3 // ICoreWebView2ContextMenuItemCollection.get_Count
	slotItemsAt                    = 4 // .GetValueAtIndex
	slotItemsRemoveAt              = 5 // .RemoveValueAtIndex
	slotItemName                   = 3 // ICoreWebView2ContextMenuItem.get_Name
	slotItemKind                   = 8 // .get_Kind
)

// menuFilter is the ContextMenuRequested handler on one web view at a time.
type menuFilter struct {
	webview unsafe.Pointer
	token   int64
}

// attach adds the handler to wv; on the web view it is already on, it is added afresh.
func (m *menuFilter) attach(wv unsafe.Pointer) error {
	if wv == nil {
		return nil
	}
	var wv11 unsafe.Pointer
	hr, _, _ := syscall.SyscallN(comSlot(wv, slotQueryInterface), uintptr(wv), uintptr(unsafe.Pointer(&iidWebView2_11)), uintptr(unsafe.Pointer(&wv11)))
	if hr != 0 || wv11 == nil {
		return syscall.Errno(hr) // a WebView2 runtime older than 1.0.1185: Inspect stays
	}
	defer syscall.SyscallN(comSlot(wv11, slotRelease), uintptr(wv11))
	if m.webview == wv {
		syscall.SyscallN(comSlot(wv11, slotRemoveContextMenuRequested), uintptr(wv11), uintptr(m.token))
	}
	var token int64
	hr, _, _ = syscall.SyscallN(comSlot(wv11, slotAddContextMenuRequested), uintptr(wv11), uintptr(unsafe.Pointer(menuHandler())), uintptr(unsafe.Pointer(&token)))
	if hr != 0 {
		return syscall.Errno(hr)
	}
	m.webview, m.token = wv, token
	return nil
}

// comHandler is a COM event handler: IUnknown and Invoke.
type comHandler struct{ table *[4]uintptr }

var menuHandler = sync.OnceValue(func() *comHandler {
	return &comHandler{&[4]uintptr{
		windows.NewCallback(func(this *comHandler, _ *windows.GUID, out **comHandler) uintptr { *out = this; return 0 }),
		windows.NewCallback(func(*comHandler) uintptr { return 1 }),
		windows.NewCallback(func(*comHandler) uintptr { return 1 }),
		windows.NewCallback(func(_ *comHandler, _, args unsafe.Pointer) uintptr { filterMenu(args); return 0 }),
	}}
})

// filterMenu takes the items not kept out of the menu WebView2 is about to show.
func filterMenu(args unsafe.Pointer) {
	if args == nil {
		return
	}
	var items unsafe.Pointer
	if hr, _, _ := syscall.SyscallN(comSlot(args, slotArgsMenuItems), uintptr(args), uintptr(unsafe.Pointer(&items))); hr != 0 || items == nil {
		return
	}
	defer syscall.SyscallN(comSlot(items, slotRelease), uintptr(items))
	var n uint32
	syscall.SyscallN(comSlot(items, slotItemsCount), uintptr(items), uintptr(unsafe.Pointer(&n)))
	list := make([]menuItem, n)
	for i := range list {
		var it unsafe.Pointer
		if hr, _, _ := syscall.SyscallN(comSlot(items, slotItemsAt), uintptr(items), uintptr(i), uintptr(unsafe.Pointer(&it))); hr != 0 || it == nil {
			return
		}
		var name *uint16
		if hr, _, _ := syscall.SyscallN(comSlot(it, slotItemName), uintptr(it), uintptr(unsafe.Pointer(&name))); hr == 0 && name != nil {
			list[i].name = windows.UTF16PtrToString(name)
			windows.CoTaskMemFree(unsafe.Pointer(name))
		}
		syscall.SyscallN(comSlot(it, slotItemKind), uintptr(it), uintptr(unsafe.Pointer(&list[i].kind)))
		syscall.SyscallN(comSlot(it, slotRelease), uintptr(it))
	}
	for _, i := range menuRemovals(list) {
		syscall.SyscallN(comSlot(items, slotItemsRemoveAt), uintptr(items), uintptr(i))
	}
}

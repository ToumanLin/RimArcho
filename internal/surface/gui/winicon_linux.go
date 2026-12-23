//go:build cgo

package gui

import (
	"errors"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// followArchoIcon gives the running window the icon ui.archo.motion off asks for (16 §8.6), with
// gtk_window_set_icon on GTK's main thread: on X11 it replaces _NET_WM_ICON, for the desktops
// that show it. GNOME Shell 46 does not: its dock and Alt+Tab take the icon from a desktop
// entry. Neither does Wayland, where GTK 3 windows have no icon and the call changes nothing. Wails sets a window's icon
// only when it creates it (Options.Icon), so the window already opens with the right one.
func followArchoIcon(win *application.WebviewWindow, k *archoIcon, archo bool) {
	k.start(archo, func(archo bool) {
		application.InvokeAsync(func() {
			window := uintptr(win.NativeWindow())
			if window == 0 {
				return
			}
			if err := setGTKIcon(window, windowIcon(archo)); err != nil {
				application.Get().Logger.Warn("window icon", "error", err)
			}
		})
	})
}

// gtkIcon holds the GTK and GdkPixbuf functions setGTKIcon calls, reached through purego
// like the side buttons' (sidebuttons_linux.go).
var gtkIcon struct {
	once sync.Once
	err  error

	loaderNew    func() uintptr
	loaderWrite  func(loader uintptr, buf *byte, count uintptr, gerror uintptr) int32
	loaderClose  func(loader uintptr, gerror uintptr) int32
	loaderPixbuf func(loader uintptr) uintptr
	setIcon      func(window, pixbuf uintptr)
	unref        func(object uintptr)
}

func loadGTKIcon() error {
	gtkIcon.once.Do(func() {
		for _, f := range []struct {
			fn   any
			name string
		}{
			{&gtkIcon.loaderNew, "gdk_pixbuf_loader_new"},
			{&gtkIcon.loaderWrite, "gdk_pixbuf_loader_write"},
			{&gtkIcon.loaderClose, "gdk_pixbuf_loader_close"},
			{&gtkIcon.loaderPixbuf, "gdk_pixbuf_loader_get_pixbuf"},
			{&gtkIcon.setIcon, "gtk_window_set_icon"},
			{&gtkIcon.unref, "g_object_unref"},
		} {
			sym, err := purego.Dlsym(purego.RTLD_DEFAULT, f.name)
			if err != nil {
				gtkIcon.err = err
				return
			}
			purego.RegisterFunc(f.fn, sym)
		}
	})
	return gtkIcon.err
}

// setGTKIcon makes a PNG the icon of a GtkWindow. Main thread only.
func setGTKIcon(window uintptr, png []byte) error {
	if err := loadGTKIcon(); err != nil {
		return err
	}
	if len(png) == 0 {
		return errors.New("no icon")
	}
	loader := gtkIcon.loaderNew()
	defer gtkIcon.unref(loader) // and the pixbuf with it: the window holds its own reference
	written := gtkIcon.loaderWrite(loader, &png[0], uintptr(len(png)), 0)
	runtime.KeepAlive(png)
	closed := gtkIcon.loaderClose(loader, 0) // always: a loader must be closed before it is freed
	pixbuf := gtkIcon.loaderPixbuf(loader)
	if written == 0 || closed == 0 || pixbuf == 0 {
		return errors.New("GdkPixbuf cannot read the icon")
	}
	gtkIcon.setIcon(window, pixbuf)
	return nil
}

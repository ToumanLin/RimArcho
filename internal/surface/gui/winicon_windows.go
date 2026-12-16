//go:build windows || cgo

package gui

import (
	"sync"
	"syscall"

	"github.com/ToumanLin/RimArcho/internal/icon"
	"github.com/ToumanLin/RimArcho/internal/winres"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

var (
	user32       = syscall.NewLazyDLL("user32.dll")
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	findResource = kernel32.NewProc("FindResourceW")
	getModule    = kernel32.NewProc("GetModuleHandleW")
	getMetrics   = user32.NewProc("GetSystemMetrics")
)

const (
	rtGroupIcon = 14 // RT_GROUP_ICON
	smCxIcon    = 11 // SM_CXICON
)

// windowIcon is the PNG Wails turns into the window's icon when the exe has no icon group 3
// (a development build; release builds carry it, 16 §8.6): nil when the exe has one, else
// the icon drawn at the system's large-icon size (32 px at 100 %), the only size Wails
// uses. Drawing at 256 px cost 43 MB of start-up heap for a 32 px result. With Archo off
// the exe's icon is replaced once the window shows (followArchoIcon).
func windowIcon(archo bool) []byte {
	h, _, _ := getModule.Call(0)
	if r, _, _ := findResource.Call(h, uintptr(winres.IconGroupID), rtGroupIcon); r != 0 {
		return nil
	}
	size, _, _ := getMetrics.Call(smCxIcon)
	if size < 16 || size > 256 {
		size = 32
	}
	return icon.Of(archo, int(size))
}

// followArchoIcon gives the window the icon ui.archo.motion off asks for (16 §8.6): WM_SETICON with
// a small (title bar, Alt+Tab's small list) and a big icon (taskbar, Alt+Tab), drawn at the
// system's sizes. The exe's own icon, which Explorer, shortcuts and a pinned taskbar button
// show, is a resource and keeps Archo. Opened with Archo off, the window gets Pearl as it shows.
func followArchoIcon(win *application.WebviewWindow, k *archoIcon, archo bool) {
	var mu sync.Mutex
	var small, big w32.HICON // the icons set last, destroyed when replaced
	apply := func(archo bool) {
		application.InvokeAsync(func() {
			hwnd := w32.HWND(win.NativeWindow())
			if hwnd == 0 {
				return
			}
			s, _ := w32.CreateSmallHIconFromImage(icon.Of(archo, sysSize(w32.SM_CXSMICON, 16)))
			b, _ := w32.CreateLargeHIconFromImage(icon.Of(archo, sysSize(w32.SM_CXICON, 32)))
			if s == 0 || b == 0 {
				return
			}
			w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_SMALL, uintptr(s))
			w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_BIG, uintptr(b))
			mu.Lock()
			oldS, oldB := small, big
			small, big = s, b
			mu.Unlock()
			if oldS != 0 {
				w32.DestroyIcon(oldS)
			}
			if oldB != 0 {
				w32.DestroyIcon(oldB)
			}
		})
	}
	k.start(archo, apply)
	if !archo {
		var once sync.Once
		win.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
			once.Do(func() {
				k.mu.Lock()
				now := k.archo
				k.mu.Unlock()
				if !now {
					apply(false)
				}
			})
		})
	}
}

func sysSize(metric, def int) int {
	if s := w32.GetSystemMetrics(metric); s >= 16 && s <= 256 {
		return s
	}
	return def
}

//go:build !windows && cgo

package gui

import "github.com/wailsapp/wails/v3/pkg/application"

// followDesktops is for WebView2's popup (Windows only, vdesk_windows.go). WebKitGTK and
// WKWebView draw inside the window and open no top-level window of their own (RimArcho's menus
// are drawn by the page), so a workspace or Space switch moves or hides everything RimArcho
// shows (16 §8.2).
func followDesktops(*application.WebviewWindow, string) {}

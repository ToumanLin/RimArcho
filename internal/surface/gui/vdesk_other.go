//go:build !windows && cgo

package gui

import "github.com/wailsapp/wails/v3/pkg/application"

// followDesktops is for WebView2's popup (Windows only, vdesk_windows.go). WebKitGTK draws
// inside the GTK window and opens no top-level window of its own, so a workspace switch
// moves or hides everything RimArcho shows (16 §8.2).
func followDesktops(*application.WebviewWindow) {}

//go:build !windows && cgo

package gui

import "github.com/wailsapp/wails/v3/pkg/application"

// lowMemoryWhenAway and keepNoBodies are WebView2's (Windows only).
func lowMemoryWhenAway(*application.WebviewWindow) *memoryTarget { return nil }
func keepNoBodies(*application.WebviewWindow)                    {}

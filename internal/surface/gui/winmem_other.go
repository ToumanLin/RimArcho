//go:build !windows && cgo

package gui

import "github.com/wailsapp/wails/v3/pkg/application"

// lowMemoryWhenAway and keepNoBodies are WebView2's (Windows only); WebKitGTK and macOS's
// WKWebView need neither (16 §8.2). Neither has a memory target a running view can be given:
// WebKitGTK's memory-pressure settings apply only before its web context starts, which Wails
// creates without exposing, and WKWebView has no such setting at all; both web processes free
// caches themselves when the system runs short of memory (macOS's memory-pressure
// notifications). Wails opens no inspector session on either, so no response bodies are kept
// for one.
func lowMemoryWhenAway(*application.WebviewWindow) *memoryTarget { return nil }
func keepNoBodies(*application.WebviewWindow)                    {}

// keepTabInPage undoes what Wails does with Tab at the page's end on Windows only.
func keepTabInPage(*application.WebviewWindow) {}

// noDevTools is WebView2's; on Linux noDeveloperExtras (webkit_linux.go) does its work.
func noDevTools(*application.WebviewWindow) {}

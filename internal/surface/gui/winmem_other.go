//go:build !windows && cgo

package gui

import "github.com/wailsapp/wails/v3/pkg/application"

// lowMemoryWhenAway and keepNoBodies are WebView2's (Windows only); WebKitGTK needs neither
// (16 §8.2). It has no memory target a running view can be given: its memory-pressure
// settings apply only before its web context starts, which Wails creates without exposing,
// and its web process already frees caches when the system runs short of memory. Wails
// opens no inspector session on WebKitGTK, so no response bodies are kept for one.
func lowMemoryWhenAway(*application.WebviewWindow) *memoryTarget { return nil }
func keepNoBodies(*application.WebviewWindow)                    {}

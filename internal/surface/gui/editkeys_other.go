//go:build !linux && (windows || cgo)

package gui

import "github.com/wailsapp/wails/v3/pkg/application"

// wireEditKeys: WebView2 and WKWebView pass ctrl+z and ctrl+shift+z to the page; only the
// Linux window needs the hook (editkeys_linux.go).
func wireEditKeys(*application.WebviewWindow) {}

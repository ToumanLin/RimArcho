//go:build cgo

package gui

import "github.com/wailsapp/wails/v3/pkg/application"

// noDevTools: on Linux noDeveloperExtras (webkit_linux.go) does its work.
func noDevTools(*application.WebviewWindow) {}

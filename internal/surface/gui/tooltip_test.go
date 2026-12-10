//go:build windows || cgo

package gui

import (
	"io/fs"
	"regexp"
	"testing"
)

// TestNativeTooltipHidesOnScreenChange: a screen change asks the window to take away a native
// tooltip (the Linux window's GTK tooltip stays drawn under a still pointer; it also hides
// when the window loses focus, webkit_linux.go); elsewhere the call does nothing (linux-vm-d,
// 2026-12-10).
func TestNativeTooltipHidesOnScreenChange(t *testing.T) {
	(&API{}).HideTooltip() // no platform hook: nothing happens
	hidden := 0
	old := tooltipHide
	tooltipHide = func() { hidden++ }
	defer func() { tooltipHide = old }()
	(&API{}).HideTooltip()
	if hidden != 1 {
		t.Fatalf("HideTooltip called the hook %d times", hidden)
	}
	src, err := fs.ReadFile(assets, "assets/js/navigation.js")
	if err != nil {
		t.Fatal(err)
	}
	// history calls no service (rule16_3w3), so it announces the screen and the window
	// bridge asks for the tooltip to go
	entering := regexp.MustCompile(`(?s)export function pageEntering\(name\) \{.*?\n\}`).Find(src)
	if !regexp.MustCompile(`new Event\("archo-screen"\)`).Match(entering) {
		t.Fatal("pageEntering does not announce the screen change")
	}
	bridge, err := fs.ReadFile(assets, "assets/js/window-theme.js")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?s)addEventListener\?\.\("archo-screen".*?api\.HideTooltip\(\)`).Match(bridge) {
		t.Fatal("no listener asks the window to hide its tooltip on a screen change")
	}
}

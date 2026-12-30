//go:build cgo

package gui

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// TestRule16MacMenu: the macOS menu bar has the text field keys (undo, copy, paste, select
// all), Close, Full Screen and Quit, and nothing of Wails' default that leaves or reloads the
// page: no Reload, Developer Tools, zoom or link to Wails' website (16 §8.5).
func TestRule16MacMenu(t *testing.T) {
	application.New(application.Options{Name: "RimArcho"}) // the app menu takes its name
	m := macMenu()
	for _, has := range []string{"Quit RimArcho", "Close", "Undo", "Redo", "Cut", "Copy", "Paste", "Select All", "Toggle Full Screen", "Minimize"} {
		if m.FindByLabel(has) == nil {
			t.Errorf("no %q", has)
		}
	}
	for _, not := range []string{"Reload", "Force Reload", "Open Developer Tools", "Actual Size", "Zoom In", "Zoom Out", "Learn More"} {
		if m.FindByLabel(not) != nil {
			t.Errorf("%q is there", not)
		}
	}
}

// TestRule16MacTabReachesButtons: Tab reaches buttons and links on macOS, not only text
// fields, whatever Keyboard navigation in System Settings says (16 §3.5).
func TestRule16MacTabReachesButtons(t *testing.T) {
	var o application.WebviewWindowOptions
	platformWindow(nil, &o)
	if !o.Mac.WebviewPreferences.TabFocusesLinks.Get() {
		t.Error("Tab stops only at text fields")
	}
}

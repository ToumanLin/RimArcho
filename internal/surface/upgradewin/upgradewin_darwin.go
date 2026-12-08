// Package upgradewin shows a small native window while the database upgrades,
// before the GUI window opens (04 §4, 16 §8.1).
package upgradewin

import (
	_ "embed"
	"os/exec"
)

// On macOS the Window is a small AppKit panel that osascript runs from mac_progress.js (16
// §8.1): no tool to install, no cgo. Without a desktop session osascript fails and the
// upgrade goes on without a window.

//go:embed mac_progress.js
var macProgress string

//go:embed mac_error.js
var macError string

// osascript is replaced by tests.
var osascript = "/usr/bin/osascript"

// Open shows the progress window, or returns nil when osascript cannot start.
func Open(title, text string) *Window {
	c := exec.Command(osascript, "-l", "JavaScript", "-e", macProgress, title, text)
	in, err := c.StdinPipe()
	if err != nil || c.Start() != nil {
		return nil
	}
	return &Window{cmd: c, in: in}
}

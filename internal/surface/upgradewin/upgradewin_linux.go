// Package upgradewin shows a small native window while the database upgrades,
// before the GUI window opens (04 §4, 16 §8.1).
package upgradewin

import (
	"os"
	"os/exec"
)

// On Linux the Window is zenity's progress dialog (16 §8.1), or nil without zenity or a
// desktop.

// desktop reports whether a dialog can show: GTK needs a display.
func desktop() bool { return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" }

// Open shows the progress dialog, or returns nil when zenity or the desktop is missing.
func Open(title, text string) *Window {
	zenity, err := exec.LookPath("zenity")
	if err != nil || !desktop() {
		return nil
	}
	c := exec.Command(zenity, "--progress", "--title="+title, "--text="+text, "--no-cancel", "--auto-close", "--width=380")
	in, err := c.StdinPipe()
	if err != nil || c.Start() != nil {
		return nil
	}
	return &Window{cmd: c, in: in}
}

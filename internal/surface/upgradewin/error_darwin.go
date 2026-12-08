package upgradewin

import "os/exec"

// ShowError shows a startup error in an alert and waits until it is closed (16 §8.1). Without
// a desktop session the caller's stderr line is all there is.
func ShowError(title, text string) {
	exec.Command(osascript, "-l", "JavaScript", "-e", macError, title, text).Run()
}

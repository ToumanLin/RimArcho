//go:build !linux

package inhibit

import "errors"

// Session is Linux's (Windows blocks through the window, uninstall_windows.go in the GUI).
func Session(app, reason string) (*Blocker, error) {
	return nil, errors.New("session-end blocks are Linux only")
}

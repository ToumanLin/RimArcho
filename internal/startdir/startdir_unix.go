//go:build !windows

// Package startdir moves a program started in a folder that was deleted meanwhile to the home
// folder, before any other package looks for the working directory: Wails' internal/debug asks
// for it in its init and panics without one. Go runs the inits of independent packages in the
// order of their import paths, so this one (standard library only) comes before Wails'.
package startdir

import "os"

func init() { leaveDeleted() }

func leaveDeleted() {
	if _, err := os.Getwd(); err == nil {
		return
	}
	for _, dir := range []string{os.Getenv("HOME"), "/"} {
		if dir != "" && os.Chdir(dir) == nil {
			return
		}
	}
}

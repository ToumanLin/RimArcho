package cli

import "golang.org/x/sys/unix"

// The terminal's settings requests on macOS.
const termiosGet, termiosSet = unix.TIOCGETA, unix.TIOCSETA

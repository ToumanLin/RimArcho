package cli

import "golang.org/x/sys/unix"

// The terminal's settings requests on Linux.
const termiosGet, termiosSet = unix.TCGETS, unix.TCSETS

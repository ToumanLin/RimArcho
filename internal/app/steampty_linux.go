package app

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// The terminal's settings requests on Linux.
const termiosGet, termiosSet = unix.TCGETS, unix.TCSETS

// ptyUnlock unlocks the new pseudo-terminal behind /dev/ptmx and returns its slave's name.
func ptyUnlock(fd int) (string, error) {
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		return "", err
	}
	n, err := unix.IoctlGetUint32(fd, unix.TIOCGPTN)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("/dev/pts/%d", n), nil
}

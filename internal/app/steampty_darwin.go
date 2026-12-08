package app

import (
	"bytes"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The terminal's settings requests on macOS.
const termiosGet, termiosSet = unix.TIOCGETA, unix.TIOCSETA

// ptyUnlock grants and unlocks the new pseudo-terminal behind /dev/ptmx and returns its slave's
// name (/dev/ttysNNN): what libc's grantpt, unlockpt and ptsname do on macOS.
func ptyUnlock(fd int) (string, error) {
	if err := unix.IoctlSetInt(fd, unix.TIOCPTYGRANT, 0); err != nil {
		return "", err
	}
	if err := unix.IoctlSetInt(fd, unix.TIOCPTYUNLK, 0); err != nil {
		return "", err
	}
	var name [128]byte // TIOCPTYGNAME's buffer
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(unix.TIOCPTYGNAME), uintptr(unsafe.Pointer(&name[0]))); e != 0 {
		return "", e
	}
	if i := bytes.IndexByte(name[:], 0); i >= 0 {
		return string(name[:i]), nil
	}
	return "", syscall.EINVAL
}

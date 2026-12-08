package cli

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// testPTYName unlocks a Linux pseudo-terminal and names its slave.
func testPTYName(fd int) (string, error) {
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		return "", err
	}
	n, err := unix.IoctlGetUint32(fd, unix.TIOCGPTN)
	return fmt.Sprintf("/dev/pts/%d", n), err
}

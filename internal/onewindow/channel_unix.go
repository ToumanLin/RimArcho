//go:build !windows

package onewindow

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
)

// maxPath: a Unix socket's path is limited to 104 (macOS) or 108 bytes.
const maxPath = 100

// address is a socket in a folder only this user can write; "" where there is none.
func address(home string) string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if runtime.GOOS == "darwin" {
		dir = os.TempDir() // the user's own there
	}
	if p := filepath.Join(dir, "rimarcho-"+key(home)+".sock"); dir != "" && len(p) <= maxPath {
		return p
	}
	return ""
}

func dial(addr string) (net.Conn, error) { return net.DialTimeout("unix", addr, answerIn) }

// listen takes over the socket a killed RimArcho left; one that takes connections is in use.
func listen(addr string) (net.Listener, error) {
	l, err := net.Listen("unix", addr)
	if err == nil {
		return l, nil
	}
	if c, e := dial(addr); e == nil {
		c.Close()
		return nil, err
	}
	os.Remove(addr)
	return net.Listen("unix", addr)
}

// allowForeground: only Windows asks for it.
func allowForeground() {}

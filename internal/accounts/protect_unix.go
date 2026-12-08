//go:build !windows

package accounts

import (
	"os"
	"syscall"
)

// systemLink: a link owned by root is the system's own (macOS's /var, /tmp and /etc point
// into /private). Only another user's link could redirect a session.
func systemLink(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && st.Uid == 0
}

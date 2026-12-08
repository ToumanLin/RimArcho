//go:build !windows

package accounts

import (
	"errors"
	"os"
	"syscall"
)

func protect([]byte) ([]byte, error) {
	return nil, errors.New("account sessions require Windows DPAPI")
}
func unprotect([]byte) ([]byte, error) { return nil, ErrSession }
func privateDir(string) error          { return ErrSession }

// systemLink: a link owned by root is the system's own (macOS's /var, /tmp and /etc point
// into /private). Only another user's link could redirect a session.
func systemLink(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && st.Uid == 0
}

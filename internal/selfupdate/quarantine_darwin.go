package selfupdate

import (
	"errors"
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// QuarantineAttr is the extended attribute macOS puts on what a browser downloads;
// Gatekeeper checks an app carrying it before its first start.
const QuarantineAttr = "com.apple.quarantine"

// Quarantined reports whether path itself carries the quarantine attribute.
func Quarantined(path string) bool {
	_, err := unix.Lgetxattr(path, QuarantineAttr, nil)
	return err == nil
}

// ClearQuarantine removes the quarantine attribute from root and everything in it, as
// `xattr -dr com.apple.quarantine` does. Links are not followed.
func ClearQuarantine(root string) error {
	return filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := unix.Lremovexattr(path, QuarantineAttr); err != nil && !errors.Is(err, unix.ENOATTR) {
			return &fs.PathError{Op: "removexattr", Path: path, Err: err}
		}
		return nil
	})
}

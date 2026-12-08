//go:build !windows

package source

import "path/filepath"

// VolumeRoot is the mount point of the file system holding path (MountRoot); "/" when it
// cannot be told. path need not exist.
func VolumeRoot(path string) string {
	if root, err := MountRoot(path); err == nil {
		return root
	}
	return string(filepath.Separator)
}

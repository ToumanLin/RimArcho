//go:build !windows

package source

import "path/filepath"

// VolumeFS is unknown outside Windows: symbolic links work on the usual file systems.
func VolumeFS(dir string) string { return "" }

// VolumeRoot is the mount point of the file system holding path (MountRoot); "/" when it
// cannot be told. path need not exist.
func VolumeRoot(path string) string {
	if root, err := MountRoot(path); err == nil {
		return root
	}
	return string(filepath.Separator)
}

// FixedVolume is not known outside Windows: any mounted file system counts.
func FixedVolume(path string) bool { return true }

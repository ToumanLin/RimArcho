//go:build !windows && !linux

package source

// VolumeFS is unknown on macOS: symbolic links work on the usual file systems.
func VolumeFS(dir string) string { return "" }

// FixedVolume is not known on macOS: any mounted file system counts.
func FixedVolume(path string) bool { return true }

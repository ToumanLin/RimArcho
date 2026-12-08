//go:build !windows && !linux && !darwin

package source

// VolumeFS is unknown here: symbolic links work on the usual file systems.
func VolumeFS(dir string) string { return "" }

// FixedVolume is not known here: any mounted file system counts.
func FixedVolume(path string) bool { return true }

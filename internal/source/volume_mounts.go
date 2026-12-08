package source

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/procfs"
)

// mountFor is the mount holding path: by its mount point (rootOf, MountRoot on Linux, follows
// device numbers) when the path exists, else by its name.
func mountFor(list []procfs.Mount, rootOf func(string) (string, error), p string) (procfs.Mount, bool) {
	if abs, err := filepath.Abs(p); err == nil && !strings.HasPrefix(p, "/") {
		p = abs
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	if root, err := rootOf(p); err == nil {
		for i := len(list) - 1; i >= 0; i-- {
			if path.Clean(list[i].Dir) == filepath.ToSlash(root) {
				return list[i], true
			}
		}
	}
	return procfs.MountOf(list, filepath.ToSlash(p))
}

func volumeFS(list []procfs.Mount, rootOf func(string) (string, error), dir string) string {
	m, ok := mountFor(list, rootOf, dir)
	if !ok {
		return ""
	}
	switch strings.ToLower(m.FS) {
	case "vfat", "msdos", "fat":
		return "FAT"
	case "exfat":
		return "exFAT"
	case "ntfs", "ntfs3":
		return "NTFS"
	}
	return m.FS
}

func fixedVolume(list []procfs.Mount, rootOf func(string) (string, error), sysRoot, path string) bool {
	m, ok := mountFor(list, rootOf, path)
	if !ok {
		return true
	}
	switch {
	case procfs.Network(m.FS), m.FS == "tmpfs", m.FS == "ramfs":
		return false
	}
	return !procfs.Removable(sysRoot, m.Device)
}

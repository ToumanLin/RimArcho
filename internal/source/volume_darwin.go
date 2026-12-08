package source

import "github.com/ToumanLin/RimArcho/internal/macdisk"

// VolumeFS names the file system holding dir: "APFS", "HFS+", and in Windows' words where they
// matter, "FAT", "exFAT", "NTFS" (FAT and exFAT hold no symbolic links, 09 §3); "" when it
// cannot be told. dir need not exist.
func VolumeFS(dir string) string {
	m, ok := macdisk.MountOf(dir)
	if !ok {
		return ""
	}
	return macdisk.FSName(m)
}

// FixedVolume reports whether path is on a fixed disk, internal or external: not removable
// media (cards, USB sticks), a disk image or a network share (RimArcho keeps Mod downloads
// off those by default, 11 §1).
func FixedVolume(path string) bool {
	m, ok := macdisk.MountOf(path)
	return !ok || macdisk.Fixed(m, macdisk.DiskInfo)
}

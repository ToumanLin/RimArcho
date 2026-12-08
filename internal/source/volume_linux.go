package source

import (
	"os"

	"github.com/ToumanLin/RimArcho/internal/procfs"
)

func mounts() []procfs.Mount {
	f, err := os.Open("/proc/self/mounts")
	if err != nil {
		return nil
	}
	defer f.Close()
	return procfs.Mounts(f)
}

// VolumeFS names the file system holding dir in Windows' words where they matter ("FAT",
// "exFAT", "NTFS"; otherwise the kernel's name, "ext4", "btrfs"); "" when it cannot be told.
// FAT and exFAT hold no symbolic links (09 §3).
func VolumeFS(dir string) string { return volumeFS(mounts(), MountRoot, dir) }

// FixedVolume reports whether path is on a fixed disk: not a removable disk (USB stick,
// card, optical), a network share or memory (RimArcho keeps Mod downloads off those by
// default, 11 §1).
func FixedVolume(path string) bool { return fixedVolume(mounts(), MountRoot, "/sys", path) }

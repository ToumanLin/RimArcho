package source

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// VolumeFS names the file system of the volume holding dir ("NTFS", "exFAT", "FAT32" …;
// "" when it cannot be read). Directory junctions need NTFS or ReFS (09 §3).
func VolumeFS(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	p, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return ""
	}
	root := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumePathName(p, &root[0], uint32(len(root))); err != nil {
		return ""
	}
	name := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumeInformation(&root[0], nil, 0, nil, nil, nil, &name[0], uint32(len(name))); err != nil {
		return ""
	}
	return windows.UTF16ToString(name)
}

// VolumeRoot is the root folder of the volume holding path ("D:\\", or a folder a volume is
// mounted on); the path's volume name when Windows cannot tell. path need not exist.
func VolumeRoot(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.VolumeName(path) + `\`
	}
	p, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return filepath.VolumeName(abs) + `\`
	}
	root := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumePathName(p, &root[0], uint32(len(root))); err != nil {
		return filepath.VolumeName(abs) + `\`
	}
	return windows.UTF16ToString(root)
}

// FixedVolume reports whether path is on a fixed drive: not removable, optical, network
// or a RAM disk (RimArcho keeps Mod downloads off those by default, 11 §1).
func FixedVolume(path string) bool {
	p, err := windows.UTF16PtrFromString(VolumeRoot(path))
	if err != nil {
		return false
	}
	return windows.GetDriveType(p) == windows.DRIVE_FIXED
}

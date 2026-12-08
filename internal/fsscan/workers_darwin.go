package fsscan

import "github.com/ToumanLin/RimArcho/internal/macdisk"

// storageKind is diskutil's SolidState for the disk under the volume holding path (an APFS
// volume's physical store); network shares and disk images are unknown.
func storageKind(path string) diskKind {
	m, ok := macdisk.MountOf(path)
	if !ok {
		return diskUnknown
	}
	switch macdisk.Kind(m, macdisk.DiskInfo) {
	case 1:
		return diskSSD
	case 2:
		return diskRotating
	}
	return diskUnknown
}

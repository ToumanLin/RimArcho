package env

import "github.com/ToumanLin/RimArcho/internal/macdisk"

// fixedDrives are "/" and the volumes under /Volumes on fixed disks, internal or external
// (macdisk.FixedMounts): the system's hidden volumes, read-only ones, network shares,
// removable media and disk images are left out.
func fixedDrives() []string { return macdisk.FixedMounts(macdisk.Mounts(), macdisk.DiskInfo) }

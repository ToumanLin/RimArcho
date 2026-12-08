package env

import (
	"os"

	"github.com/ToumanLin/RimArcho/internal/procfs"
)

// fixedDrives are the mount points of this computer's fixed disks ("/", "/mnt/games"), from
// /proc/self/mounts: see fixedMounts.
func fixedDrives() []string {
	f, err := os.Open("/proc/self/mounts")
	if err != nil {
		return nil
	}
	defer f.Close()
	return fixedMounts(procfs.Mounts(f), "/sys")
}

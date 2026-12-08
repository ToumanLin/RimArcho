package env

import (
	"path"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/procfs"
)

// fixedMounts are the mount points of disk file systems in list, each once, in mount order:
// kernel and memory file systems, snaps and other loop images, network shares, removable
// disks (sysRoot's removable flag) and the system's own folders (/boot, /snap …) are left
// out, as Windows leaves out network, removable and optical drives. The disks are not
// touched to find this.
func fixedMounts(list []procfs.Mount, sysRoot string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range list {
		dir := path.Clean(m.Dir)
		switch {
		case seen[dir], procfs.Pseudo(m.FS), procfs.Network(m.FS),
			!strings.HasPrefix(m.Device, "/dev/"), strings.HasPrefix(m.Device, "/dev/loop"),
			systemMount(dir), procfs.Removable(sysRoot, m.Device):
			continue
		}
		seen[dir] = true
		out = append(out, dir)
	}
	return out
}

// systemMount: folders that hold the system, never games.
func systemMount(dir string) bool {
	for _, p := range []string{"/boot", "/snap", "/var/snap", "/proc", "/sys", "/dev", "/run/user", "/efi"} {
		if dir == p || strings.HasPrefix(dir, p+"/") {
			return true
		}
	}
	return false
}

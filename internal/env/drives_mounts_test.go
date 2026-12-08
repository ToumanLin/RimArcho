package env

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/procfs"
	"github.com/ToumanLin/RimArcho/internal/testkit/fakesys"
)

// TestRule03LinuxFixedDrives: on Linux the "fixed drives" searched for games folders (03
// §3.2) are the mount points of disk file systems: kernel and memory file systems, snaps
// and other loop images, network shares, removable disks and optical media (sysfs's
// removable flag) and the system's own folders are left out.
func TestRule03LinuxFixedDrives(t *testing.T) {
	sys := t.TempDir()
	fakesys.Block(t, sys, "nvme0n1", "0", "nvme0n1p1", "nvme0n1p15", "nvme0n1p16")
	fakesys.Block(t, sys, "sda", "0", "sda1")
	fakesys.Block(t, sys, "sdb", "1", "sdb1")
	fakesys.Block(t, sys, "sr0", "1")
	mounts := `sysfs /sys sysfs rw 0 0
proc /proc proc rw 0 0
tmpfs /run tmpfs rw 0 0
/dev/nvme0n1p1 / ext4 rw 0 0
/dev/loop0 /snap/core24/2307 squashfs ro 0 0
/dev/nvme0n1p16 /boot ext4 rw 0 0
/dev/nvme0n1p15 /boot/efi vfat rw 0 0
/dev/sda1 /mnt/Game\040Disk ntfs3 rw 0 0
/dev/sda1 /mnt/Game\040Disk ntfs3 rw 0 0
/dev/sdb1 /media/me/STICK vfat rw 0 0
/dev/sr0 /media/me/CIDATA iso9660 ro 0 0
nas:/export /mnt/nas nfs4 rw 0 0
gvfsd-fuse /run/user/1000/gvfs fuse.gvfsd-fuse rw 0 0
/dev/loop7 /mnt/image ext4 rw 0 0
`
	got := fixedMounts(procfs.Mounts(strings.NewReader(mounts)), sys)
	if want := []string{"/", "/mnt/Game Disk"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("fixed mounts %q, want %q", got, want)
	}
}

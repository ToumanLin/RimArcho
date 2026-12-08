package source

import (
	"errors"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/procfs"
	"github.com/ToumanLin/RimArcho/internal/testkit/fakesys"
)

const linuxMounts = `/dev/nvme0n1p2 / ext4 rw 0 0
tmpfs /tmp tmpfs rw 0 0
/dev/sdb1 /media/me/STICK vfat rw 0 0
/dev/sdc1 /mnt/card exfat rw 0 0
/dev/nvme1n1p1 /mnt/data ntfs3 rw 0 0
/dev/sr0 /media/me/CIDATA iso9660 ro 0 0
nas:/export /mnt/nas nfs4 rw 0 0
/dev/nvme1n1p2 /mnt/btr btrfs rw 0 0
`

// TestRule09LinuxVolumeFS: Linux names the file system the way the junction check reads
// it (09 §3): FAT and exFAT, whose folders hold no symbolic links, as on Windows.
func TestRule09LinuxVolumeFS(t *testing.T) {
	list := procfs.Mounts(strings.NewReader(linuxMounts))
	noRoot := func(string) (string, error) { return "", errors.New("not mounted here") }
	for dir, want := range map[string]string{
		"/home/me/.steam":         "ext4",
		"/media/me/STICK/Mods":    "FAT",
		"/mnt/card/x":             "exFAT",
		"/mnt/data/SteamLibrary":  "NTFS",
		"/mnt/btr":                "btrfs",
		"/mnt/datax/not-the-same": "ext4",
	} {
		if got := volumeFS(list, noRoot, dir); got != want {
			t.Errorf("%s: %q, want %q", dir, got, want)
		}
	}
	// the mount point a device number finds wins over the name (a bind mount, a link)
	bound := func(string) (string, error) { return "/mnt/card", nil }
	if got := volumeFS(list, bound, "/home/me/link-to-card"); got != "exFAT" {
		t.Errorf("by mount root: %q", got)
	}
	if got := volumeFS(nil, noRoot, "/x"); got != "" {
		t.Errorf("no mounts: %q", got)
	}
}

// TestRule11LinuxFixedVolume: downloads stay off removable disks, network shares and memory
// by default (11 §1); Linux tells removable disks by sysfs's removable flag.
func TestRule11LinuxFixedVolume(t *testing.T) {
	sys := t.TempDir()
	fakesys.Block(t, sys, "sdb", "1", "sdb1")
	fakesys.Block(t, sys, "sdc", "0", "sdc1")
	fakesys.Block(t, sys, "nvme0n1", "0", "nvme0n1p2")
	fakesys.Block(t, sys, "sr0", "1")
	list := procfs.Mounts(strings.NewReader(linuxMounts))
	noRoot := func(string) (string, error) { return "", errors.New("no") }
	for p, want := range map[string]bool{
		"/home/me/RimArcho":   true,
		"/media/me/STICK/a":   false,
		"/mnt/card/a":         true, // a card reader that does not say it is removable
		"/media/me/CIDATA/x":  false,
		"/mnt/nas/mods":       false,
		"/tmp/x":              false,
		"/mnt/data/somewhere": true,
	} {
		if got := fixedVolume(list, noRoot, sys, p); got != want {
			t.Errorf("%s: %v, want %v", p, got, want)
		}
	}
	if !fixedVolume(nil, noRoot, sys, "/x") {
		t.Error("unknown mounts count as fixed")
	}
}

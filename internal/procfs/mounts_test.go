package procfs

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/fakesys"
)

func TestMounts(t *testing.T) {
	list := Mounts(strings.NewReader("/dev/nvme0n1p1 / ext4 rw 0 0\n/dev/sdb1 /media/me/My\\040Games vfat rw 0 0\nbad\n/dev/sdc1 /mnt/a ext4 rw 0 0\n/dev/sdd1 /mnt/a btrfs rw 0 0\n"))
	if len(list) != 4 || list[1].Dir != "/media/me/My Games" || list[1].FS != "vfat" {
		t.Fatalf("%+v", list)
	}
	for path, want := range map[string]string{"/home/me": "/", "/media/me/My Games/x": "/media/me/My Games", "/media/me/My": "/", "/mnt/a/b": "/mnt/a"} {
		if m, ok := MountOf(list, path); !ok || m.Dir != want {
			t.Errorf("MountOf(%s) = %+v", path, m)
		}
	}
	if m, _ := MountOf(list, "/mnt/a"); m.FS != "btrfs" {
		t.Errorf("a later mount on the same folder covers the earlier one: %+v", m)
	}
	if _, ok := MountOf(nil, "/x"); ok {
		t.Error("no mounts")
	}
}

func TestRemovable(t *testing.T) {
	sys := t.TempDir()
	fakesys.Block(t, sys, "sdb", "1", "sdb1")
	fakesys.Block(t, sys, "nvme0n1", "0", "nvme0n1p1")
	fakesys.Block(t, sys, "sr0", "1")
	for dev, want := range map[string]bool{"/dev/sdb1": true, "/dev/sdb": true, "/dev/nvme0n1p1": false, "/dev/sr0": true, "/dev/missing": false, "tmpfs": false} {
		if got := Removable(sys, dev); got != want {
			t.Errorf("Removable(%s) = %v", dev, got)
		}
	}
}

package macdisk

import (
	"context"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// Mounts is the mount table (getfsstat, without waiting on unresponsive network shares).
func Mounts() []Mount {
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil || n <= 0 {
		return nil
	}
	buf := make([]unix.Statfs_t, n+4)
	n, err = unix.Getfsstat(buf, unix.MNT_NOWAIT)
	if err != nil {
		return nil
	}
	out := make([]Mount, 0, n)
	for i := range buf[:n] {
		out = append(out, mountOf(&buf[i]))
	}
	return out
}

// MountOf is the mount holding p (statfs), or that of its nearest existing parent when p
// does not exist yet.
func MountOf(p string) (Mount, bool) {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	for {
		var st unix.Statfs_t
		if unix.Statfs(p, &st) == nil {
			return mountOf(&st), true
		}
		parent := filepath.Dir(p)
		if parent == p {
			return Mount{}, false
		}
		p = parent
	}
}

func mountOf(st *unix.Statfs_t) Mount {
	return Mount{Device: unix.ByteSliceToString(st.Mntfromname[:]), Dir: unix.ByteSliceToString(st.Mntonname[:]),
		FS: unix.ByteSliceToString(st.Fstypename[:]), Flags: st.Flags}
}

var infos sync.Map // device -> infoResult

type infoResult struct {
	in Info
	ok bool
}

// DiskInfo is diskutil's description of device (/dev/disk3s5), asked once per process.
func DiskInfo(device string) (Info, bool) {
	if r, ok := infos.Load(device); ok {
		return r.(infoResult).in, r.(infoResult).ok
	}
	in, ok := ParseInfo(diskutilInfo(device))
	infos.Store(device, infoResult{in, ok})
	return in, ok
}

// diskutilInfo is `diskutil info -plist device`; nil when it fails.
func diskutilInfo(device string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "/usr/sbin/diskutil", "info", "-plist", device).Output()
	if err != nil {
		return nil
	}
	return b
}

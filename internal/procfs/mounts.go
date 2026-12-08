package procfs

import (
	"bufio"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// Mount is one line of /proc/mounts: the device, where it is mounted and its file system.
type Mount struct{ Device, Dir, FS string }

// Mounts parses /proc/mounts text. Fields are space-separated with spaces, tabs, newlines
// and backslashes in names written as octal escapes (\040).
func Mounts(r io.Reader) []Mount {
	var out []Mount
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 64<<10), 1<<20)
	for s.Scan() {
		f := strings.Fields(s.Text())
		if len(f) < 3 {
			continue
		}
		out = append(out, Mount{Device: unescapeMount(f[0]), Dir: unescapeMount(f[1]), FS: f[2]})
	}
	return out
}

func unescapeMount(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// MountOf is the mount holding p (a slash path): the last mount (later mounts cover earlier ones) whose
// folder is path or one of its parents. ok is false when none is (an empty list).
func MountOf(mounts []Mount, p string) (m Mount, ok bool) {
	p = path.Clean(p)
	best := -1
	for i, mt := range mounts {
		dir := path.Clean(mt.Dir)
		if p == dir || dir == "/" || strings.HasPrefix(p, dir+"/") {
			if best < 0 || len(dir) >= len(path.Clean(mounts[best].Dir)) {
				best = i
			}
		}
	}
	if best < 0 {
		return Mount{}, false
	}
	return mounts[best], true
}

// Pseudo reports a file system that holds no files of a disk: kernel views (proc, sysfs,
// cgroup …), memory (tmpfs), read-only images (squashfs: snaps) and FUSE helpers that are
// not disks (gvfs, the document portal, VMware's block helper).
func Pseudo(fs string) bool {
	switch fs {
	case "proc", "sysfs", "devtmpfs", "devpts", "tmpfs", "ramfs", "securityfs", "cgroup", "cgroup2",
		"pstore", "bpf", "efivarfs", "autofs", "hugetlbfs", "debugfs", "tracefs", "mqueue",
		"fusectl", "configfs", "binfmt_misc", "rpc_pipefs", "nsfs", "overlay", "squashfs",
		"selinuxfs", "fuse.gvfsd-fuse", "fuse.portal", "fuse.vmware-vmblock", "fuse.snapfuse":
		return true
	}
	return false
}

// Network reports a file system on another computer (NFS, SMB, SSHFS …).
func Network(fs string) bool {
	switch fs {
	case "nfs", "nfs4", "cifs", "smb3", "smbfs", "fuse.sshfs", "9p", "afs", "ceph", "glusterfs", "fuse.rclone", "davfs", "fuse.davfs2":
		return true
	}
	return false
}

// Removable reports whether a block device (/dev/sdb1, /dev/mapper/x) is on a disk the
// kernel marks removable (/sys/block/<disk>/removable: USB sticks, card readers, optical
// drives). sysRoot is /sys (tests pass a synthetic one).
func Removable(sysRoot, device string) bool {
	if !strings.HasPrefix(device, "/dev/") {
		return false
	}
	if p, err := filepath.EvalSymlinks(device); err == nil {
		device = p
	}
	name := filepath.Base(device)
	block := filepath.Join(sysRoot, "class", "block", name)
	if p, err := filepath.EvalSymlinks(block); err == nil {
		block = p
	}
	// a partition's removable flag is its disk's: the parent folder in sysfs
	if _, err := os.Stat(filepath.Join(block, "partition")); err == nil {
		block = filepath.Dir(block)
	}
	b, err := os.ReadFile(filepath.Join(block, "removable"))
	return err == nil && strings.TrimSpace(string(b)) == "1"
}

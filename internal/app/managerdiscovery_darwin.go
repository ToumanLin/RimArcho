package app

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// managerProcessFolders reads this user's processes (other users' arguments are unreadable),
// at most 5,000: see macProcessManagerFolders.
func managerProcessFolders() []string {
	procs, err := darwinProcs()
	if err != nil {
		return nil
	}
	self := uint32(os.Geteuid())
	var out []string
	seen := map[string]bool{}
	n := 0
	for _, p := range procs {
		if p.zombie || p.uid != self {
			continue
		}
		if n++; n > 5000 {
			break
		}
		b, err := unix.SysctlRaw("kern.procargs2", p.pid)
		if err != nil {
			continue
		}
		for _, d := range macProcessManagerFolders(procargsArgv(b)) {
			if !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	return out
}

// managerShortcutFolders are the manager apps in /Applications and ~/Applications.
func managerShortcutFolders() []string {
	dirs := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	return macAppManagerFolders(dirs)
}

func managerRanFolders() []string { return nil }

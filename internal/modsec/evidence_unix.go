//go:build unix

package modsec

import (
	"os"
	"syscall"
)

func evidenceLink(info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0
}

func singleLink(_ *os.File, info os.FileInfo) bool {
	return info.Sys().(*syscall.Stat_t).Nlink == 1
}

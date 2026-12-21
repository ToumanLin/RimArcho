package app

import (
	"golang.org/x/sys/windows"
	"strings"
)

func steamRecoveryOffline() bool {
	p, ok := listProcessesKnown(func(name []uint16) bool { return strings.EqualFold(windows.UTF16ToString(name), "steam.exe") }, false)
	return ok && len(p) == 0
}

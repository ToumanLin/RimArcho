package gametest

import (
	"os/exec"
	"syscall"
)

func peakMemoryMB(pid int) int64 { return peakMemoryAt("/proc", pid) }

// detach: the game is killed when RimArcho ends, so no test game is left behind (20 §2).
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}

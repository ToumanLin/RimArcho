package app

import (
	"os/exec"
	"syscall"
)

// tieChildBeforeStart: on Linux the child gets SIGKILL when this process ends (Pdeathsig);
// the game it starts is tied to it the same way (gametest).
func tieChildBeforeStart(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL
}

func tieChild(int) {}

//go:build !windows

package app

import (
	"os"
	"os/exec"
	"syscall"
)

// startSupervisor starts a resident session's supervisor in a session of its own, its output into log.
func startSupervisor(exe, home string, args []string, log string) (int, error) {
	if exe == "" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return 0, err
		}
	}
	out, err := os.Create(log)
	if err != nil {
		return 0, err
	}
	defer out.Close()
	cmd := exec.Command(exe, args...)
	cmd.Env = ChildEnv(home)
	cmd.Stdout, cmd.Stderr = out, out
	hideWindow(cmd)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	go cmd.Wait() // reap it if this process outlives it
	return pid, nil
}

// killProcess ends a process at once.
func killProcess(pid int) error {
	return syscall.Kill(pid, syscall.SIGKILL)
}

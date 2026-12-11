package app

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// startSupervisor starts a resident session's supervisor with no console, in a process group of
// its own (a Ctrl+C in the terminal that started it does not reach it), its output into log.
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
	const detachedProcess = 0x00000008
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: detachedProcess | windows.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	cmd.Process.Release()
	return pid, nil
}

// killProcess ends a process at once.
func killProcess(pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1)
}

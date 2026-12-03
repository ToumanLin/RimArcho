//go:build !windows

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// startHiddenSteamCMD runs SteamCMD hidden in a process group of its own, its output in the
// log that is read (as startWorkshopCMD's hidden runs), and its input a pipe RimArcho never
// writes to or closes while it runs: a prompt waits instead of reading the end of its input
// as an empty password (11 §3).
func startHiddenSteamCMD(exe string, args []string) (SteamCMDProc, error) {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	hideWindow(cmd)
	env, err := steamCMDEnv(exe)
	if err != nil {
		return nil, err
	}
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	path := steamCMDConsoleLog(exe)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	log, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	in, hold, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	cmd.Stdin = in
	if err := cmd.Start(); err != nil {
		hold.Close()
		return nil, steamCMDStartError(exe, "", err)
	}
	return &hiddenProcess{workshopProcess: &workshopProcess{Cmd: cmd, group: true}, hold: hold}, nil
}

// hiddenProcess holds its input open until it ends.
type hiddenProcess struct {
	*workshopProcess
	hold *os.File
}

func (p *hiddenProcess) Wait() error {
	defer p.hold.Close()
	return p.workshopProcess.Wait()
}

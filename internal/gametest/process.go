package gametest

import (
	"os/exec"
)

// Process is a started game: an exec.Cmd, or one started on a hidden desktop (20 §2).
type Process interface {
	Pid() int
	Kill() error
	// Wait waits for the game to exit; ExitCode is then its code (-1 when unknown).
	Wait() error
	ExitCode() int
	// Exited: the game has been reaped.
	Exited() bool
}

type cmdProcess struct{ cmd *exec.Cmd }

func (p cmdProcess) Pid() int     { return p.cmd.Process.Pid }
func (p cmdProcess) Kill() error  { return p.cmd.Process.Kill() }
func (p cmdProcess) Wait() error  { return p.cmd.Wait() }
func (p cmdProcess) Exited() bool { return p.cmd.ProcessState != nil }
func (p cmdProcess) ExitCode() int {
	if p.cmd.ProcessState == nil {
		return -1
	}
	return p.cmd.ProcessState.ExitCode()
}

// CmdProcess is the Process of a started exec.Cmd (for tests that stand in for a hidden start).
func CmdProcess(cmd *exec.Cmd) Process { return cmdProcess{cmd} }

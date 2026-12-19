package gametest

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

type stoppingGame struct {
	Process
	err    error
	reaped bool
}

func (p stoppingGame) Pid() int      { return 0 }
func (p stoppingGame) Kill() error   { return p.err }
func (p stoppingGame) Exited() bool  { return p.reaped }
func (p stoppingGame) ExitCode() int { return 0 }

// TestRule20ProbeExit: 20 §2. A probe that quits just before TerminateProcess
// is a completed run. A missing exit, failed Wait or another syscall is not.
func TestRule20ProbeExit(t *testing.T) {
	denied := os.NewSyscallError("TerminateProcess", windows.ERROR_ACCESS_DENIED)
	waitFailure := errors.New("wait failed")
	for _, tc := range []struct {
		name       string
		kill, wait error
		exited, ok bool
	}{
		{"exited", denied, nil, true, true},
		{"not reaped", denied, nil, false, false},
		{"wait failed", denied, waitFailure, true, false},
		{"handle denied", os.NewSyscallError("DuplicateHandle", windows.ERROR_ACCESS_DENIED), nil, true, false},
		{"other error", os.NewSyscallError("TerminateProcess", windows.ERROR_INVALID_PARAMETER), nil, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gameRun{proc: stoppingGame{err: tc.kill, reaped: tc.exited}, done: make(chan error, 1), result: &Result{}}
			g.done <- tc.wait
			err := g.stop()
			if (err == nil) != tc.ok || (!tc.ok && !errors.Is(err, tc.kill)) || (tc.wait != nil && !errors.Is(err, tc.wait)) {
				t.Fatalf("stop: %v", err)
			}
		})
	}
}

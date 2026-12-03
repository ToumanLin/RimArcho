package app

import (
	"errors"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// startWritten starts a program a test has just written. Another parallel test's fork can
// still hold the file open for writing for a moment, which Linux refuses with ETXTBSY; it
// clears as soon as that child runs exec.
func startWritten(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	path, args, env := cmd.Path, cmd.Args, cmd.Env
	for i := 0; ; i++ {
		err := cmd.Start()
		if err == nil {
			return
		}
		if !errors.Is(err, syscall.ETXTBSY) || i == 50 {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
		*cmd = exec.Cmd{Path: path, Args: args, Env: env}
	}
}

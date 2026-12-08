package gametest

import (
	"context"
	"errors"
	"os/exec"
	"testing"
)

// 20 §2 "Logs": the game is launched without a console (DETACHED_PROCESS), so terminal
// Ctrl+C reaches only RimArcho.
func TestRule20GameStartsDetached(t *testing.T) {
	o := testOptions(t, "idle", false)
	var flags uint32
	o.Start = func(cmd *exec.Cmd) error {
		if cmd.SysProcAttr != nil {
			flags = cmd.SysProcAttr.CreationFlags
		}
		return errors.New("not started")
	}
	Run(context.Background(), o)
	const detachedProcess = 0x00000008
	if flags&detachedProcess == 0 {
		t.Fatalf("creation flags %#x lack DETACHED_PROCESS", flags)
	}
}

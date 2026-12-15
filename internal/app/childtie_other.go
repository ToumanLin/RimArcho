//go:build !windows && !linux

package app

import "os/exec"

// tieChildBeforeStart and tieChild: elsewhere nothing ties a helper to this process; the
// window's close stops it through its task.
func tieChildBeforeStart(*exec.Cmd) {}

func tieChild(int) {}

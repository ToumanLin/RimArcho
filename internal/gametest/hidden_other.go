//go:build !windows

package gametest

import (
	"errors"
	"os/exec"
)

func terminateAfterExit(error) bool { return false }

// startHidden: a hidden desktop is a Windows feature; other systems run the game visibly.
func startHidden(*exec.Cmd) (Process, string, error) {
	return nil, "", errors.New("gametest: hidden runs need Windows")
}

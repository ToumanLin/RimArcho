//go:build !windows

package mcp

import "os/exec"

// tieJob: elsewhere a job's session ends through its owner (RIMARCHO_SESSION_OWNER) and its
// game through Pdeathsig (Linux).
func tieJob(int) {}

// hideWindow: no console windows to hide outside Windows.
func hideWindow(*exec.Cmd) {}

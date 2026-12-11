//go:build !windows

package gametest

// displaysOff: only Windows is asked; elsewhere the displays count as on.
func displaysOff() bool { return false }

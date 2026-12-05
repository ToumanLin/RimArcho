//go:build !windows

package app

// windowsBuild is 0 off Windows (feedback.PingOS reads only the OS then).
func windowsBuild() int { return 0 }

//go:build !windows && !linux

package env

func fixedDrives() []string { return nil }

//go:build !windows && !linux && !darwin

package env

func fixedDrives() []string { return nil }

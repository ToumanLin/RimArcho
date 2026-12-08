//go:build !windows && !linux

package app

func managerProcessFolders() []string  { return nil }
func managerShortcutFolders() []string { return nil }
func managerRanFolders() []string      { return nil }

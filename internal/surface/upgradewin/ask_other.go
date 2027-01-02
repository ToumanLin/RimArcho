//go:build !windows

package upgradewin

// ShowInfo is used on Windows only, like Ask.
func ShowInfo(title, text string) {}

// Ask is used on Windows only (RimArcho running with low rights, 04 §4).
func Ask(title, text string) bool { return false }

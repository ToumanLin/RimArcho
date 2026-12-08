//go:build !windows && !linux && !darwin

package upgradewin

// ShowError does nothing here (the BSDs).
func ShowError(title, text string) {}

//go:build !darwin

package selfupdate

// Quarantined: only macOS has the quarantine attribute.
func Quarantined(string) bool { return false }

// ClearQuarantine: only macOS has the quarantine attribute.
func ClearQuarantine(string) error { return nil }

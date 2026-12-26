//go:build !windows

package tui

// wideRunes: only the classic Windows console draws ambiguous characters by its font.
func wideRunes([]rune) map[rune]bool { return nil }

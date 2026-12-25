//go:build !windows

package gametest

// loadSteamLibrary: the stop is tested end to end on Windows; steamlib_linux_test.go covers
// how Linux finds the library.
func loadSteamLibrary(string) error { return nil }

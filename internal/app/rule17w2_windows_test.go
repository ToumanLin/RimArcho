package app

import (
	"testing"

	"golang.org/x/sys/windows"
)

// 17 §4 "Safety" 6: tests open no windows: SteamCMD stubs that would get a console of their
// own get one without a window (newConsole is CREATE_NO_WINDOW in this test binary).
func TestRule17TestSteamCMDConsoleHasNoWindow(t *testing.T) {
	if newConsole != windows.CREATE_NO_WINDOW {
		t.Fatalf("newConsole is %#x in tests, want CREATE_NO_WINDOW", newConsole)
	}
}

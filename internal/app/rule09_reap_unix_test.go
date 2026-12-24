//go:build linux || darwin

package app

import (
	"testing"
	"time"
)

// 09 §4: a game RimArcho starts directly is waited for, so when it exits it is reaped at once
// and no zombie stays a child of the window until the window closes (Linux VM 12-10:
// "[RimWorld] <defunct>" under rimarcho for 18 minutes).
func TestRule09LaunchedGameIsReaped(t *testing.T) {
	done, err := startReapedTo("/bin/sh", []string{"-c", "exit 3"}, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the exited program was not reaped within 10 s")
	}
}

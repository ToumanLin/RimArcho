package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Valve's SteamCMD for macOS is an Intel program: without Rosetta 2 steamcmd.sh cannot start it
// and exits 126 ("bad CPU type in executable"). Every way RimArcho runs SteamCMD says to install
// Rosetta instead of passing on the shell's words; a run whose output RimArcho does not read
// says so when Rosetta is missing.
func TestSteamCMDNeedsRosetta(t *testing.T) {
	old := rosettaInstalled
	rosettaInstalled = func() bool { return false }
	t.Cleanup(func() { rosettaInstalled = old })
	exe := filepath.Join(t.TempDir(), "steamcmd.sh")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho 'steamcmd.sh: line 37: steamcmd: Bad CPU type in executable' >&2\nexit 126\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, run := range []func() error{
		func() error { _, err := runSteamCMD(exe, nil); return err },
		func() error { _, err := runBranchSteamCMD(context.Background(), exe, nil); return err },
		func() error {
			p, err := startWorkshopCMD(exe, nil, false)
			if err != nil {
				return err
			}
			return p.Wait()
		},
	} {
		err := run()
		var rosetta *steamCMDRosettaError
		if !errors.As(err, &rosetta) || !strings.Contains(err.Error(), "softwareupdate --install-rosetta") {
			t.Fatalf("got %v, want the Rosetta hint", err)
		}
	}
}

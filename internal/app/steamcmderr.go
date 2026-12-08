package app

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

type steamCMDLibraryError struct{ cause error }

func (e *steamCMDLibraryError) Error() string {
	return "SteamCMD could not start; it needs 32-bit libraries. Install lib32gcc-s1 on Debian/Ubuntu, glibc.i686 and libstdc++.i686 on Fedora, or lib32-gcc-libs on Arch, then retry"
}
func (e *steamCMDLibraryError) Unwrap() error { return e.cause }

// steamCMDRosettaError: Valve's SteamCMD for macOS is an x86_64 program (2026-12-08: the
// bootstrap and the updated steamcmd alike); on Apple silicon it runs only under Rosetta 2.
type steamCMDRosettaError struct{ cause error }

func (e *steamCMDRosettaError) Error() string {
	return "SteamCMD could not start; Valve's SteamCMD for macOS is an Intel program and needs Rosetta 2. Install it with `softwareupdate --install-rosetta`, then retry"
}
func (e *steamCMDRosettaError) Unwrap() error { return e.cause }

// rosettaInstalled: Rosetta 2 can run Intel programs here (always on an Intel Mac).
var rosettaInstalled = func() bool {
	if runtime.GOARCH != "arm64" {
		return true
	}
	_, err := os.Stat("/Library/Apple/usr/libexec/oah/libRosettaRuntime")
	return err == nil
}

// Shell launchers report a missing ELF loader or shared library as exit 126/127; on macOS
// steamcmd.sh reports an Intel program without Rosetta as exit 126 ("bad CPU type").
// Do not expose raw output: it can contain Steam authentication details.
func steamCMDStartError(exe, output string, err error) error {
	if err == nil || runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return err
	}
	var exit *exec.ExitError
	if runtime.GOOS == "darwin" {
		cpu := strings.Contains(strings.ToLower(output), "bad cpu type")
		if cpu || errors.As(err, &exit) && exit.ExitCode() == 126 && output == "" && !rosettaInstalled() {
			return &steamCMDRosettaError{cause: err}
		}
		return err
	}
	missing := errors.As(err, &exit) && (exit.ExitCode() == 126 || exit.ExitCode() == 127)
	missing = missing || strings.Contains(output, "error while loading shared libraries")
	if errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Stat(exe); statErr == nil {
			missing = true
		}
	}
	if !missing {
		return err
	}
	return &steamCMDLibraryError{cause: err}
}

// steamCMDUpdatedItself: SteamCMD exits 7 from the run in which it updated itself, even
// though the script ran (the first download after installing it; VM round 2026-11-10).
func steamCMDUpdatedItself(err error) bool {
	var exit interface{ ExitCode() int }
	return errors.As(err, &exit) && exit.ExitCode() == 7
}

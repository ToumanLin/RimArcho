package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var replaceWorkshopFile = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReplaceFileW")

// The Connector currently ships on Windows. Keep the exact file displaced
// by the atomic replace, not a copy made before the last possible edit.
func replaceSteamFile(dst *os.Root, tmp, name string, c connectorEvent) error {
	dir := filepath.Dir(name)
	if filepath.Dir(tmp) != dir {
		return fmt.Errorf("repair staging directory changed")
	}
	// ReplaceFileW needs absolute paths. Hold the parent open without delete
	// sharing, and check that it is the same directory reached through Root.
	parent := filepath.Join(dst.Name(), dir)
	f, err := os.Open(parent)
	if err != nil {
		return err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil {
		return err
	}
	expected, err := dst.Stat(dir)
	if err != nil || !os.SameFile(actual, expected) {
		return fmt.Errorf("Workshop directory changed")
	}
	backup := tmp + ".previous"
	var paths [3]*uint16
	for i, leaf := range []string{name, tmp, backup} {
		paths[i], err = windows.UTF16PtrFromString(filepath.Join(dst.Name(), leaf))
		if err != nil {
			return err
		}
	}
	ok, _, callErr := replaceWorkshopFile.Call(uintptr(unsafe.Pointer(paths[0])),
		uintptr(unsafe.Pointer(paths[1])), uintptr(unsafe.Pointer(paths[2])), 0, 0, 0)
	if ok == 0 {
		if _, statErr := dst.Lstat(backup); statErr == nil {
			return fmt.Errorf("repair interrupted; previous file kept at %q: %w", backup, callErr)
		}
		return os.NewSyscallError("ReplaceFileW", callErr)
	}
	if err := checkSteamOriginal(dst, backup, c); err != nil {
		return fmt.Errorf("concurrent edit during repair of %q; previous file kept at %q: %w", name, backup, err)
	}
	if err := checkSteamContent(dst, name, c); err != nil {
		return fmt.Errorf("repair verification failed; previous file kept at %q: %w", backup, err)
	}
	return dst.Remove(backup)
}

func checkSteamOriginal(root *os.Root, name string, c connectorEvent) error {
	return checkSteamOriginalContext(context.Background(), root, name, c)
}

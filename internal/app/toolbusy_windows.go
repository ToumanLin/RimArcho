package app

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// toolIdle refuses while any process runs an executable inside the tool's
// directory (17 §2.1). A process elsewhere with the same name, such as a
// player's own SteamCMD in another folder, does not block RimArcho's copy.
// Refuse replacement even when a process that could be the tool cannot be
// inspected. Never truncate a running executable and rely on a later write
// error to protect it.
func toolIdle(name, dir string) error {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return errors.New("cannot check whether the tool is in use")
	}
	defer windows.CloseHandle(snap)
	root, abs := realOrAbs(dir), dir
	if a, err := filepath.Abs(dir); err == nil {
		abs = a
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	var names map[string]bool // lower-case file names in the tool tree, read on first need
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if pe.ProcessID == 0 {
			continue
		}
		if image, ok := processImage(pe.ProcessID, buf); ok {
			if source.Within(image, root) || source.Within(image, abs) {
				return errors.New("tool is in use; close it before updating or removing it")
			}
			continue
		}
		if processGone(pe.ProcessID) {
			continue // it exited after the snapshot
		}
		// It cannot be opened (another user's, a protected process). Fall back to
		// its name: one that could be the tool refuses.
		exe := strings.ToLower(windows.UTF16ToString(pe.ExeFile[:]))
		if names == nil {
			names = toolFileNames(dir)
		}
		if strings.TrimSuffix(exe, ".exe") == name || names[exe] {
			return errors.New("cannot check whether the tool is in use")
		}
	}
	if err != windows.ERROR_NO_MORE_FILES {
		return errors.New("cannot check whether the tool is in use")
	}
	return nil
}

func processImage(pid uint32, buf []uint16) (string, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(h)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return "", false
	}
	return windows.UTF16ToString(buf[:n]), true
}

// processGone: no process has this ID any more, or it has exited and only a handle keeps it.
// A process that cannot be opened for another reason counts as running.
func processGone(pid uint32) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(h)
	const stillActive = 259
	var code uint32
	return windows.GetExitCodeProcess(h, &code) == nil && code != stillActive
}

func toolFileNames(dir string) map[string]bool {
	names := map[string]bool{}
	_ = filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			names[strings.ToLower(entry.Name())] = true
		}
		return nil
	})
	return names
}

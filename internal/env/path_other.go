//go:build !windows

package env

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/ToumanLin/RimArcho/internal/vdf"
)

// PathKey normalises a path for comparison. macOS volumes (APFS, HFS+) ignore case by
// default, as Windows does; Linux file systems do not.
func PathKey(p string) string {
	if runtime.GOOS == "darwin" {
		return strings.ToLower(filepath.Clean(p))
	}
	return filepath.Clean(p)
}

func registrySteamPath() string { return "" }

func steamActiveUser() (uint32, string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return 0, ""
	}
	b, err := os.ReadFile(steamRegistryFile(home))
	if err != nil {
		return 0, ""
	}
	n, err := vdf.Parse(b)
	if err != nil {
		return 0, ""
	}
	steam := n.Get("Registry").Get("HKCU").Get("Software").Get("Valve").Get("Steam")
	id, err := strconv.ParseUint(steam.Str("ActiveProcess", "ActiveUser"), 10, 32)
	if err != nil || id == 0 {
		return 0, ""
	}
	pid, err := strconv.Atoi(steam.Str("ActiveProcess", "pid"))
	if err != nil || pid <= 0 {
		return 0, ""
	}
	if err := syscall.Kill(pid, 0); err != nil && err != syscall.EPERM {
		return 0, ""
	}
	return uint32(id), steam.Str("AutoLoginUser")
}

// steamRegistryFile is the Steam client's registry.vdf: ~/.steam on Linux, the Steam
// folder in Application Support on macOS.
func steamRegistryFile(home string) string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "Steam", "registry.vdf")
	}
	return filepath.Join(home, ".steam", "registry.vdf")
}

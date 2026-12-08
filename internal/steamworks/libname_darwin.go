package steamworks

import (
	"debug/macho"
	"fmt"
	"path/filepath"
	"runtime"
)

// LibName is the Steam API library the worker loads from its runtime folder.
const LibName = "libsteam_api.dylib"

// LibCandidates are where a Mac game install keeps LibName, first match wins: 1.7.5028
// beside the executable in RimWorld.app (a universal x86_64 + arm64 library; the x64 folder
// beside it is the Intel runtime's copy), 1.6 in RimWorldMac.app's Unity plugins, where
// Steamworks.NET ships it inside steam_api.bundle (1.6 not checked on a real Mac).
func LibCandidates(gameRoot string) []string {
	app16 := filepath.Join(gameRoot, "RimWorldMac.app", "Contents")
	return []string{
		filepath.Join(gameRoot, LibName),
		filepath.Join(gameRoot, "RimWorld.app", "Contents", "MacOS", LibName),
		filepath.Join(app16, "PlugIns", "steam_api.bundle", "Contents", "MacOS", LibName),
		filepath.Join(app16, "Plugins", "steam_api.bundle", "Contents", "MacOS", LibName),
		filepath.Join(app16, "PlugIns", LibName),
		filepath.Join(app16, "Plugins", LibName),
	}
}

// CheckLib refuses a Mac library without code for this process's architecture (an Intel-only
// library on Apple silicon, where dlopen would only say "incompatible architecture").
func CheckLib(path string) error {
	want := map[string]macho.Cpu{"arm64": macho.CpuArm64, "amd64": macho.CpuAmd64}[runtime.GOARCH]
	if ff, err := macho.OpenFat(path); err == nil {
		defer ff.Close()
		for _, a := range ff.Arches {
			if a.Cpu == want {
				return nil
			}
		}
	} else if f, err := macho.Open(path); err == nil {
		defer f.Close()
		if f.Cpu == want {
			return nil
		}
	} else {
		return nil // not Mach-O: dlopen says why
	}
	return fmt.Errorf("the game's %s has no %s code", LibName, runtime.GOARCH)
}

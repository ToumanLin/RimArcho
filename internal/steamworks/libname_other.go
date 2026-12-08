//go:build !windows && !darwin

package steamworks

import "path/filepath"

// LibName is the Steam API library the worker loads from its runtime folder.
const LibName = "libsteam_api.so"

// LibCandidates are where a native Linux game install keeps LibName (1.6:
// RimWorldLinux_Data/Plugins). A Windows game under Proton has only steam_api64.dll, which a
// Linux process cannot load.
func LibCandidates(gameRoot string) []string {
	return []string{
		filepath.Join(gameRoot, LibName),
		filepath.Join(gameRoot, "RimWorldLinux_Data", "Plugins", "x86_64", LibName),
		filepath.Join(gameRoot, "RimWorldLinux_Data", "Plugins", LibName),
	}
}

// CheckLib: the system loader reports a library it cannot load.
func CheckLib(string) error { return nil }

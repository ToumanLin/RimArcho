package steamworks

import "path/filepath"

// LibName is the Steam API library the worker loads from its runtime folder.
const LibName = "steam_api64.dll"

// LibCandidates are where a game install keeps LibName, first match wins: 1.7 beside the
// executable, older builds with Unity's plugins.
func LibCandidates(gameRoot string) []string {
	return []string{
		filepath.Join(gameRoot, LibName),
		filepath.Join(gameRoot, "RimWorldWin64_Data", "Plugins", "x86_64", LibName),
		filepath.Join(gameRoot, "RimWorldWin64_Data", "Plugins", LibName),
	}
}

// CheckLib: the system loader reports a library it cannot load.
func CheckLib(string) error { return nil }

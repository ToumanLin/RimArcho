package steamworks

import "path/filepath"

// LibName is the Steam API library the worker loads from its runtime folder.
const LibName = "libsteam_api.dylib"

// LibCandidates are where a game install keeps LibName (RimWorldMac.app's Unity plugins;
// not checked on a real Mac).
func LibCandidates(gameRoot string) []string {
	return []string{
		filepath.Join(gameRoot, LibName),
		filepath.Join(gameRoot, "RimWorldMac.app", "Contents", "PlugIns", LibName),
		filepath.Join(gameRoot, "RimWorldMac.app", "Contents", "Plugins", LibName),
	}
}

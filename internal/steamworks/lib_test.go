package steamworks

import (
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// 11 §2 "Bounded child process": the worker loads the game's own Steam API library, the one
// its system can load: steam_api64.dll on Windows (1.7 beside the executable, older builds
// with Unity's plugins), libsteam_api.so for the native Linux game (1.7.5028 beside the
// executable, 1.6 in RimWorldLinux_Data/Plugins). A Windows game under Proton offers no
// library a Linux process can load. On macOS the library is libsteam_api.dylib: 1.7.5028 in
// RimWorld.app/Contents/MacOS, 1.6 in RimWorldMac.app's steam_api.bundle. Windows x64, Linux
// x64 and macOS run the worker.
func TestRule11SteamLibraryPerSystem(t *testing.T) {
	t.Parallel()
	root := filepath.Join("games", "RimWorld")
	want := map[string][]string{
		"windows": {filepath.Join(root, "steam_api64.dll"), filepath.Join(root, "RimWorldWin64_Data", "Plugins", "x86_64", "steam_api64.dll"), filepath.Join(root, "RimWorldWin64_Data", "Plugins", "steam_api64.dll")},
		"darwin": {filepath.Join(root, "libsteam_api.dylib"), filepath.Join(root, "RimWorld.app", "Contents", "MacOS", "libsteam_api.dylib"),
			filepath.Join(root, "RimWorldMac.app", "Contents", "PlugIns", "steam_api.bundle", "Contents", "MacOS", "libsteam_api.dylib"),
			filepath.Join(root, "RimWorldMac.app", "Contents", "Plugins", "steam_api.bundle", "Contents", "MacOS", "libsteam_api.dylib"),
			filepath.Join(root, "RimWorldMac.app", "Contents", "PlugIns", "libsteam_api.dylib"), filepath.Join(root, "RimWorldMac.app", "Contents", "Plugins", "libsteam_api.dylib")},
		"linux": {filepath.Join(root, "libsteam_api.so"), filepath.Join(root, "RimWorldLinux_Data", "Plugins", "x86_64", "libsteam_api.so"), filepath.Join(root, "RimWorldLinux_Data", "Plugins", "libsteam_api.so")},
	}[runtime.GOOS]
	if want != nil && !slices.Equal(LibCandidates(root), want) {
		t.Errorf("library candidates on %s:\n%v\nwant\n%v", runtime.GOOS, LibCandidates(root), want)
	}
	if got, w := Supported, (runtime.GOOS == "windows" || runtime.GOOS == "linux") && runtime.GOARCH == "amd64" || runtime.GOOS == "darwin"; got != w {
		t.Errorf("Supported = %v on %s/%s", got, runtime.GOOS, runtime.GOARCH)
	}
}

// cLayout lays out C fields of the given sizes with #pragma pack(pack): each field aligned
// to min(its size, pack), the struct padded to its largest alignment. It returns the offsets
// and the size.
func cLayout(pack int, sizes ...int) ([]int, int) {
	var offs []int
	at, most := 0, 1
	for _, s := range sizes {
		a := min(s, pack)
		most = max(most, a)
		at = (at + a - 1) / a * a
		offs = append(offs, at)
		at += s
	}
	return offs, (at + most - 1) / most * most
}

// 11 §2: Steam's callback structs are packed to 8 bytes on Windows and to 4 on Linux and
// macOS (steam_api_common.h, VALVE_CALLBACK_PACK_*), and GetAPICallResult refuses a buffer
// of another size, so the worker reads each result at its system's offsets.
func TestRule11CallbackPacking(t *testing.T) {
	t.Parallel()
	if !Supported {
		t.Skip("no Steam worker on this system")
	}
	pack := 4
	if runtime.GOOS == "windows" {
		pack = 8
	}
	// RemoteStorage(Un)subscribePublishedFileResult_t { EResult; PublishedFileId_t }
	if _, size := cLayout(pack, 4, 8); size != subscribeResultSize {
		t.Errorf("subscribe result: %d bytes, want %d", subscribeResultSize, size)
	}
	// CreateItemResult_t { EResult; PublishedFileId_t; bool m_bUserNeedsToAcceptWorkshopLegalAgreement }
	if offs, size := cLayout(pack, 4, 8, 1); size != createItemSize || offs[1] != createItemID || offs[2] != createItemLegal {
		t.Errorf("CreateItemResult_t: %d bytes, ID at %d, legal at %d; want %d, %d, %d", createItemSize, createItemID, createItemLegal, size, offs[1], offs[2])
	}
	// SubmitItemUpdateResult_t { EResult; bool; PublishedFileId_t }: the same on both
	if offs, size := cLayout(pack, 4, 1, 8); size != 16 || offs[1] != 4 || offs[2] != 8 {
		t.Errorf("SubmitItemUpdateResult_t: %v %d", offs, size)
	}
	// Set/GetUserItemVoteResult_t { PublishedFileId_t; EResult; bool… }: the same on both
	if offs, size := cLayout(pack, 8, 4, 1, 1, 1); size != voteSize || offs[1] != 8 || offs[2] != 12 {
		t.Errorf("vote result: %v %d", offs, size)
	}
}

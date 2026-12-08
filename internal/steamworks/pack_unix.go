//go:build (linux && amd64) || darwin

package steamworks

// Callback structs use 4-byte packing on Linux and macOS (VALVE_CALLBACK_PACK_SMALL), so a
// uint64 after an EResult starts at 4, not 8. GetAPICallResult refuses a buffer of the wrong size.
const (
	// RemoteStorage(Un)subscribePublishedFileResult_t { EResult; PublishedFileId_t }
	subscribeResultSize = 12
	// CreateItemResult_t { EResult; PublishedFileId_t; bool }
	createItemSize, createItemID, createItemLegal = 16, 4, 12
)

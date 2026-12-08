//go:build windows && amd64

package steamworks

// Callback structs use 8-byte packing on Windows (VALVE_CALLBACK_PACK_LARGE).
const (
	// RemoteStorage(Un)subscribePublishedFileResult_t { EResult; PublishedFileId_t }
	subscribeResultSize = 16
	// CreateItemResult_t { EResult; PublishedFileId_t; bool }
	createItemSize, createItemID, createItemLegal = 24, 8, 16
)

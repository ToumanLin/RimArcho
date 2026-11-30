package steamworks

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PublishRequest is the JSON file passed to `steam-worker publish <absolute file>`.
// It lives outside Content, so it cannot become part of the Workshop item.
// Visibility nil leaves Steam's current/default visibility unchanged.
type PublishRequest struct {
	ID          uint64   `json:"id"`
	Content     string   `json:"content"`
	Preview     string   `json:"preview,omitempty"`
	Version     string   `json:"version"`
	Tags        []string `json:"tags"` // replace all of the item's tags: Mod and the game versions (17 §5.1)
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Note        string   `json:"note"`
	Visibility  *uint32  `json:"visibility,omitempty"`
	IDFile      string   `json:"id_file"` // source About/PublishedFileId.txt; saved immediately after CreateItem
	// Translations set the title and description for other Steam languages, each in
	// its own update after the main one (Steam's update handle holds one language).
	Translations []PublishTranslation `json:"translations,omitempty"`
}

// PublishTranslation is one Steam language's title and description.
type PublishTranslation struct {
	Language    string `json:"language"` // a Steam API language code, such as schinese
	Description string `json:"description"`
}

// VisibilityPrivate is k_ERemoteStoragePublishedFileVisibilityPrivate.
const VisibilityPrivate = 2

// DescriptionMax is Steam's description limit in bytes (k_cchPublishedDocumentDescriptionMax).
const DescriptionMax = 8000

// TagMax is Steam's limit on one tag in bytes (k_cchTagListMax is the whole list).
const TagMax = 255

// PublishLanguages are the Steam API language codes a translation may use.
var PublishLanguages = map[string]bool{"schinese": true, "tchinese": true, "japanese": true, "koreana": true, "russian": true, "german": true, "french": true, "spanish": true, "brazilian": true, "polish": true}

// ReadPublishRequest validates local inputs before loading or calling Steam.
func ReadPublishRequest(path string) (PublishRequest, error) {
	var r PublishRequest
	f, err := os.Open(path)
	if err != nil {
		return r, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return r, err
	}
	if fi.Size() > 64<<10 {
		return r, errors.New("publish request exceeds 64 KB")
	}
	if err := json.NewDecoder(f).Decode(&r); err != nil {
		return r, err
	}
	if !filepath.IsAbs(r.Content) || !filepath.IsAbs(r.IDFile) || r.Preview != "" && !filepath.IsAbs(r.Preview) {
		return r, errors.New("publish content, preview and ID file paths must be absolute")
	}
	if r.Title == "" || r.Version == "" || strings.ContainsAny(r.Version, ",\r\n") {
		return r, errors.New("publish title and version are required; version must be one tag")
	}
	if len(r.Tags) == 0 {
		return r, errors.New("publish needs at least one Workshop tag")
	}
	for _, t := range r.Tags {
		if t == "" || len(t) > TagMax || strings.ContainsAny(t, ",\r\n") {
			return r, fmt.Errorf("invalid Workshop tag %q", t)
		}
	}
	texts := append([]string{r.Content, r.Preview, r.Version, r.Title, r.Description, r.Note, r.IDFile}, r.Tags...)
	descriptions := []string{r.Description}
	for _, t := range r.Translations {
		if !PublishLanguages[t.Language] || t.Description == "" {
			return r, fmt.Errorf("invalid Workshop translation %q", t.Language)
		}
		texts = append(texts, t.Description)
		descriptions = append(descriptions, t.Description)
	}
	for _, s := range texts {
		if strings.ContainsRune(s, 0) {
			return r, errors.New("publish request contains a NUL character")
		}
	}
	for _, s := range descriptions {
		if len(s) > DescriptionMax {
			return r, fmt.Errorf("Workshop description exceeds %d bytes", DescriptionMax)
		}
	}
	if r.Visibility != nil && *r.Visibility > 3 {
		return r, errors.New("invalid Workshop visibility")
	}
	return r, nil
}

// PublishResultMessage explains the account restrictions that can reject an upload.
func PublishResultMessage(result int32) string {
	switch result {
	case 15:
		return "Steam denied access; check that this account owns RimWorld and owns the Workshop item"
	case 24:
		return "Steam denied permission; check this account's community restrictions"
	case 17:
		return "this Steam account is banned from publishing Workshop content"
	case 44:
		return "the Steam Workshop is read-only for this account; a recent password or email change can temporarily block uploads"
	case 112:
		return "this Steam account is limited and cannot publish Workshop content"
	default:
		return fmt.Sprintf("Steam rejected the Workshop upload (result %d)", result)
	}
}

// The publish operation emits these lines in addition to ERROR:
// CREATED <id> <legal-required>, UPLOAD <status> <processed> <total>,
// PUBLISHED <id> <legal-required>, DONE publish 1. Legal flags are 0 or 1.
// CREATED is emitted even if saving the new ID or submitting later fails.
const Publish = "publish"

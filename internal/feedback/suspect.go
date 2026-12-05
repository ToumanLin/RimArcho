package feedback

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"unicode/utf8"
)

// Suspect is a report of a suspicious Mod (16 §4.5 "Report a suspicious Mod"), exactly as
// the player sees it before sending: the Workshop item's ID, RimArcho's version, the security
// scan's level, its rules with their levels, the SHA-256 of each DLL and an optional note.
// Never the DLL files, paths, Mod lists or accounts. The relay stores it for the maintainer
// (POST /suspect, feedback-relay/README.md); it is never public.
type Suspect struct {
	Format   int           `json:"format"`
	Workshop string        `json:"workshop"`
	App      string        `json:"app"`
	Level    string        `json:"level"`
	Rules    []SuspectRule `json:"rules"`
	DLLs     []string      `json:"dlls"`
	Note     string        `json:"note,omitempty"`
}

// SuspectRule is one rule the scan found, with its level.
type SuspectRule struct {
	Rule  string `json:"rule"`
	Level string `json:"level"`
}

// SuspectFormat is the format the relay reads; MaxSuspectNote the note's length in
// characters (the relay refuses a longer one).
const (
	SuspectFormat  = 1
	MaxSuspectNote = 500
)

// CleanNote makes a note one line of at most MaxSuspectNote characters, as the relay
// stores it, so the preview shows what is kept.
func CleanNote(note string) string {
	note = strings.Join(strings.FieldsFunc(note, func(r rune) bool { return r < 0x20 || r == 0x7f || r == ' ' || r == ' ' }), " ")
	if utf8.RuneCountInString(note) > MaxSuspectNote {
		note = string([]rune(note)[:MaxSuspectNote])
	}
	return note
}

// Body is the JSON that is shown and sent.
func (s Suspect) Body() string {
	b, _ := json.MarshalIndent(s, "", "  ")
	return string(b)
}

// SuspectURL is the relay's report route beside its feedback route, "" when there is none.
// RIMARCHO_SUSPECT_URL names another address (VM tests send to a local stand-in).
func SuspectURL() string {
	if v := strings.TrimSpace(os.Getenv("RIMARCHO_SUSPECT_URL")); v != "" {
		return v
	}
	r := RelayURL()
	if r == "" {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSuffix(r, "/"), "/report") + "/suspect"
}

// SendSuspect posts s to endpoint. A refusal is a RelayError with the relay's code
// (slow_down, ip_daily, daily, not_found when the relay takes no reports yet).
func SendSuspect(ctx context.Context, endpoint, agent string, s Suspect) error {
	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	status, err := post(ctx, endpoint, agent, s, &out)
	if err != nil {
		return err
	}
	if status != http.StatusOK || !out.OK {
		code := out.Error
		if code == "" {
			code = http.StatusText(status)
		}
		return &RelayError{Status: status, Code: code}
	}
	return nil
}

// WorkshopItemURL is the Workshop item's page, where Steam's own "Report" is.
func WorkshopItemURL(id string) string {
	return "https://steamcommunity.com/sharedfiles/filedetails/?id=" + id
}

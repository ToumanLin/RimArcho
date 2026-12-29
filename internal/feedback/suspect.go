package feedback

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Suspect is a report of a suspicious Mod (16 §4.5 "Report a suspicious Mod"), exactly as
// the player sees it before sending: the Workshop item's ID, RimArcho's version, the security
// scan's rules and levels, DLL hashes, warning files relative to the Mod, the installed
// Workshop update time and an optional note. The relay stores it for the maintainer
// (POST /suspect, feedback-relay/README.md); it is never public.
type Suspect struct {
	Format    int           `json:"format"`
	Workshop  string        `json:"workshop"`
	App       string        `json:"app"`
	Level     string        `json:"level"`
	Rules     []SuspectRule `json:"rules"`
	DLLs      []string      `json:"dlls"`
	Note      string        `json:"note,omitempty"`
	Files     []SuspectFile `json:"files,omitempty"`
	Updated   int64         `json:"updated,omitempty"`
	Truncated bool          `json:"truncated,omitempty"`
}

// SuspectFile identifies one file behind a warning, never its absolute location.
type SuspectFile struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Rule   string `json:"rule"`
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

// Metadata replaces every path component, including the filename. Neither
// guessing login names nor preserving extensions reliably removes personal data.
func (s Suspect) Metadata() Suspect {
	s.Files = slices.Clone(s.Files)
	for i := range s.Files {
		s.Files[i].Path = "file-" + strconv.Itoa(i+1)
	}
	return s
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

// SuspectReceipt is the relay's answer to a report: its number and the token that alone reads
// the maintainer's verdict on it (SuspectStatusURL). Both are empty from a relay that keeps no
// verdicts.
type SuspectReceipt struct {
	Number      int    `json:"number"`
	Token       string `json:"token"`
	UploadToken string `json:"uploadToken,omitempty"`
}

// SendSuspect posts s to endpoint. A refusal is a RelayError with the relay's code
// (slow_down, ip_daily, daily, not_found when the relay takes no reports yet).
func SendSuspect(ctx context.Context, endpoint, agent string, s Suspect) (SuspectReceipt, error) {
	return sendSuspect(ctx, endpoint, agent, s.Metadata(), false)
}

// RequestAttachment asks for a separate, limited capability only after opt-in.
func RequestAttachment(ctx context.Context, endpoint, agent string, s Suspect) (SuspectReceipt, error) {
	return sendSuspect(ctx, endpoint, agent, s, true)
}

func sendSuspect(ctx context.Context, endpoint, agent string, s Suspect, attach bool) (SuspectReceipt, error) {
	var out struct {
		OK          bool   `json:"ok"`
		Error       string `json:"error"`
		Number      int    `json:"number"`
		Token       string `json:"token"`
		UploadToken string `json:"uploadToken,omitempty"`
	}
	client := &http.Client{Transport: http.DefaultClient.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	status, err := postJSON(ctx, client, endpoint, agent, s, &out, attach)
	if m := mainlandRetry(ctx, endpoint, "/suspect", err); m != "" {
		// 17 §2.2 "Mainland ingress": the relay was not reached; one try through the ingress
		if st, mErr := postWith(ctx, mainlandClient(), m, agent, s, &out); mErr == nil {
			status, err = st, nil
		}
	}
	if err != nil {
		return SuspectReceipt{}, err
	}
	if status != http.StatusOK || !out.OK {
		code := out.Error
		if code == "" {
			code = http.StatusText(status)
		}
		return SuspectReceipt{}, &RelayError{Status: status, Code: code}
	}
	if out.Number <= 0 || out.Token == "" {
		return SuspectReceipt{}, nil
	}
	return SuspectReceipt{Number: out.Number, Token: out.Token, UploadToken: out.UploadToken}, nil
}

// WorkshopItemURL is the Workshop item's page, where Steam's own "Report" is.
func WorkshopItemURL(id string) string {
	return "https://steamcommunity.com/sharedfiles/filedetails/?id=" + id
}

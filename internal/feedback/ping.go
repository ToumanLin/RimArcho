package feedback

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
)

// Ping is the daily usage count (16 §2.14 "Usage count"): what one install sends at most
// once a UTC day to the relay's /ping route. ID is the install's random ID (NewID): made on
// this computer, from nothing about it, the player or an account, so the relay can count each
// install once and see how long installs stay; the player can reset it or have the relay
// delete what it holds under it (Forget).
type Ping struct {
	Beta     *BetaCounts `json:"beta,omitempty"`
	Kind     string      `json:"kind"`   // always "ping"; other kinds of upload use other routes
	Format   int         `json:"format"` // PingFormat
	ID       string      `json:"id"`     // the install's random ID
	App      string      `json:"app"`    // RimArcho's version, semantic only
	Build    string      `json:"build"`  // stable or prerelease
	Surface  string      `json:"surface"`
	OS       string      `json:"os"`        // PingOS
	Lang     string      `json:"lang"`      // the interface language shown: en or a bundled locale
	LangAuto bool        `json:"lang_auto"` // ui.lang follows the system
	SysLang  string      `json:"sys_lang"`  // PingSysLang of the system's language
	Games    []string    `json:"games"`     // distinct major.minor of the Game Configs' games
}

// NewID is a new random install ID: a version 4 UUID from crypto/rand, lower case.
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand does not fail on supported systems
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

var idRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// ValidID reports whether id is an install ID as NewID makes them.
func ValidID(id string) bool { return idRe.MatchString(id) }

// PingSet numbers the kinds of data Ping carries. A yes to the usage count holds only for
// the set it was given for: when a version sends a new kind of data, raise it, so players
// who said yes are asked again (TestPingSetFields).
const PingSet = 1

// PingFormat is the record's format; it grows when a field changes meaning.
const PingFormat = 1

// PingRetentionDays is how long the relay keeps each day's count under its ID; older days
// keep only totals with no ID (feedback-relay/README.md "Usage count").
const PingRetentionDays = 180

// PingMaxGames is how many game versions a count names at most.
const PingMaxGames = 4

// PingOS is the operating system in the count's coarse words. build is Windows'
// CurrentBuildNumber (22000 and later is Windows 11), 0 when unknown.
func PingOS(goos string, build int) string {
	switch goos {
	case "windows":
		switch {
		case build >= 22000:
			return "windows-11"
		case build >= 10240:
			return "windows-10"
		}
		return "windows-other"
	case "linux":
		return "linux"
	case "darwin":
		return "macos"
	}
	return "other"
}

// PingLang is an interface language code as the count sends it: the code itself, except
// Traditional Chinese (zh-TW), which the relay's language tags write by its script, zh-Hant.
func PingLang(code string) string {
	if code == "zh-TW" {
		return "zh-Hant"
	}
	return code
}

// PingSysLang turns a system language name (zh-Hans-CN, de-DE, ja_JP.UTF-8) into its
// primary subtag, with the script for Chinese only (zh-Hans, zh-Hant); "und" when unknown.
func PingSysLang(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' })
	if len(parts) == 0 || len(parts[0]) < 2 || len(parts[0]) > 3 || s == "c" || s == "posix" {
		return "und"
	}
	for _, r := range parts[0] {
		if r < 'a' || r > 'z' {
			return "und"
		}
	}
	if parts[0] != "zh" {
		return parts[0]
	}
	for _, p := range parts[1:] {
		switch p {
		case "hant", "tw", "hk", "mo":
			return "zh-Hant"
		}
	}
	return "zh-Hans"
}

// PingGames is the distinct major.minor versions, sorted, at most PingMaxGames; unknown
// ones ("") are left out.
func PingGames(versions []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range versions {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	sort.Strings(out)
	if len(out) > PingMaxGames {
		out = out[:PingMaxGames]
	}
	return out
}

// Body is the exact text sent and shown in "what is sent": the record, one field to a line.
func (p Ping) Body() string {
	b, _ := json.MarshalIndent(p, "", "  ")
	return string(b)
}

// PingURL is the relay's usage-count route beside its report route, "" when there is none
// or RIMARCHO_USAGE_PING is "off"; RIMARCHO_USAGE_PING names another address (VM tests send
// to a local sink, so a test install is never counted).
func PingURL() string {
	if v := strings.TrimSpace(os.Getenv("RIMARCHO_USAGE_PING")); v != "" {
		if v == "off" {
			return ""
		}
		return v
	}
	r := RelayURL()
	if r == "" {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSuffix(r, "/"), "/report") + "/ping"
}

// ErrPingRetry: the count did not arrive (no connection, a timeout, the relay failed); it
// may be tried again later today. Any other error ends the day.
var ErrPingRetry = errors.New("usage count not sent; try again later")

// SendPing posts body (Ping.Body) to endpoint with client. A 2xx answer is success; a
// network error or 5xx is ErrPingRetry; any other answer is a final RelayError for today.
func SendPing(ctx context.Context, client *http.Client, endpoint, agent, body string) error {
	if err := relayAddress(endpoint); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader([]byte(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", agent)
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.Join(ErrPingRetry, err)
	}
	res.Body.Close()
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return nil
	case res.StatusCode >= 500:
		return errors.Join(ErrPingRetry, &RelayError{Status: res.StatusCode, Code: http.StatusText(res.StatusCode)})
	}
	return &RelayError{Status: res.StatusCode, Code: http.StatusText(res.StatusCode)}
}

// pingBase is the relay's address without its route, from the usage count's address.
func pingBase(pingURL string) string {
	return strings.TrimSuffix(strings.TrimSuffix(pingURL, "/"), "/ping")
}

// Held is what the relay holds under an install ID (POST /mine): its daily counts, from the
// first day to the last, and the public Mod facts sent under it (16 §2.14 "Usage count").
type Held struct {
	ConnectionTests []string `json:"connection_tests,omitempty"`
	Days            int      `json:"days"`
	First           string   `json:"first"`
	Last            string   `json:"last"`
	Facts           int      `json:"facts"`
	Retention       int      `json:"retention_days"`
	Rows            []string `json:"rows"` // each stored count as one line, newest first
}

// Mine asks the relay what it holds under id.
func Mine(ctx context.Context, client *http.Client, pingURL, agent, id string) (Held, error) {
	var h Held
	err := idCall(ctx, client, pingBase(pingURL)+"/mine", agent, id, &h)
	return h, err
}

// Forget asks the relay to delete everything it holds under id; it answers how many records
// it deleted.
func Forget(ctx context.Context, client *http.Client, pingURL, agent, id string) (int, error) {
	var out struct {
		Deleted int `json:"deleted"`
	}
	err := idCall(ctx, client, pingBase(pingURL)+"/forget", agent, id, &out)
	return out.Deleted, err
}

func idCall(ctx context.Context, client *http.Client, endpoint, agent, id string, out any) error {
	if err := relayAddress(endpoint); err != nil {
		return err
	}
	body := fmt.Sprintf(`{"id":%q}`, id)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", agent)
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(b, &e)
		if e.Error == "" {
			e.Error = http.StatusText(res.StatusCode)
		}
		return &RelayError{Status: res.StatusCode, Code: e.Error}
	}
	return json.Unmarshal(b, out)
}

// BetaCounts is optional and requires separate network research consent.
type BetaCounts struct {
	Enabled bool `json:"enabled"`
	OK      int  `json:"ok"`
	Failed  int  `json:"failed"`
}

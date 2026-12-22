package feedback

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Replies (16 §2.14 Feedback, "My reports"): the relay hands back a token with each report,
// and GET /status/<n>?t=<token> on the relay returns the issue's state and the repository
// owner's comments only. RimArcho keeps the reports it sent in ReportsFile and asks at start
// and when the Feedback page opens; nothing is pushed and nothing is sent back.
//
// A suspicious Mod report (16 §4.5) is a record of its own kind: the relay hands back its row
// number and a token the same way, and GET <suspect route>/status/<n>?t=<token> returns the
// maintainer's verdict on the reported Workshop item.

// ReportsFile is the record of sent reports inside RimArcho's data directory (02 §1).
const ReportsFile = "feedback-reports.json"

// StopAfterClose is how long a closed issue is still checked, for a late reply.
const StopAfterClose = 30 * 24 * time.Hour

// Reply is one comment by the repository owner, as plain text (never rendered as HTML).
type Reply struct {
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

// FollowUp is what the player added to a report later, as they wrote it (without the
// attachments); the page shows it between the replies.
type FollowUp struct {
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

// Status is what the relay says about one issue.
type Status struct {
	State    string     `json:"state"` // open or closed
	ClosedAt *time.Time `json:"closed_at"`
	Replies  []Reply    `json:"replies"`
}

// KindSuspect marks the record of a suspicious Mod report; an issue's Kind is empty.
const KindSuspect = "suspect"

// The maintainer's verdicts on a reported Workshop item: none yet, checked and not malicious,
// checked and malicious (on the signed known-bad list), could not be checked.
const (
	VerdictReceived  = "received"
	VerdictClean     = "clean"
	VerdictListed    = "listed"
	VerdictUnchecked = "unchecked"
)

// ReportsMu guards ReportsFile within this process (AddReport and the reply check).
var ReportsMu sync.Mutex

// Record is one sent report: the token reads its replies; LastSeenReply is the newest reply
// the player has seen on the Feedback page. State, ClosedAt and Replies are the last answer.
// A suspicious Mod report (Kind KindSuspect) has its Workshop item and the last verdict
// instead; LastSeenReply is then the newest verdict seen on the page, NotifiedAt the newest
// one the status line announced.
type Record struct {
	Number        int        `json:"number"`
	Token         string     `json:"token"`
	Title         string     `json:"title"`
	URL           string     `json:"url,omitempty"`
	SentAt        time.Time  `json:"sent_at"`
	LastSeenReply time.Time  `json:"last_seen_reply"`
	State         string     `json:"state,omitempty"`
	ClosedAt      *time.Time `json:"closed_at,omitempty"`
	Replies       []Reply    `json:"replies,omitempty"`
	FollowUps     []FollowUp `json:"follow_ups,omitempty"`
	CheckedAt     time.Time  `json:"checked_at,omitempty"`
	Gone          bool       `json:"gone,omitempty"` // the relay no longer knows it (deleted, or 180 days passed)
	Kind          string     `json:"kind,omitempty"`
	Workshop      string     `json:"workshop,omitempty"`
	Verdict       string     `json:"verdict,omitempty"`
	VerdictNote   string     `json:"verdict_note,omitempty"`
	VerdictAt     *time.Time `json:"verdict_at,omitempty"`
	NotifiedAt    time.Time  `json:"notified_at,omitempty"`
}

// Key tells records apart: an issue's number, or "s:" and a suspicious Mod report's number
// (the two count separately).
func (r Record) Key() string {
	if r.Kind == KindSuspect {
		return "s:" + strconv.Itoa(r.Number)
	}
	return strconv.Itoa(r.Number)
}

// Verdicted reports whether the maintainer has given a verdict on a suspicious Mod report.
func (r Record) Verdicted() bool {
	return r.Kind == KindSuspect && r.VerdictAt != nil && r.Verdict != "" && r.Verdict != VerdictReceived
}

// Announce reports whether the status line has yet to say the record's verdict: once per
// verdict, and not when the Feedback page already showed it.
func (r Record) Announce() bool {
	return r.Unseen() && r.Kind == KindSuspect && r.VerdictAt.After(r.NotifiedAt)
}

// Unseen reports whether the record has a reply newer than the one the player saw.
func (r Record) Unseen() bool {
	if r.Kind == KindSuspect {
		return r.Verdicted() && r.VerdictAt.After(r.LastSeenReply)
	}
	for _, p := range r.Replies {
		if p.CreatedAt.After(r.LastSeenReply) {
			return true
		}
	}
	return false
}

// Due reports whether the record is still worth asking about at now.
func (r Record) Due(now time.Time) bool {
	if r.Token == "" || r.Gone {
		return false
	}
	if r.Kind == KindSuspect {
		// a verdict may still change (a Mod checked again); asked for a while after it came
		return !r.Verdicted() || now.Sub(*r.VerdictAt) < StopAfterClose
	}
	if r.State != "closed" || r.ClosedAt == nil {
		return true
	}
	last := *r.ClosedAt
	for _, f := range r.FollowUps { // a follow-up to a closed report may still get a reply
		if f.CreatedAt.After(last) {
			last = f.CreatedAt
		}
	}
	return now.Sub(last) < StopAfterClose
}

// LoadReports reads the records in dir, newest first; a missing or broken file is none.
func LoadReports(dir string) []Record {
	b, err := os.ReadFile(filepath.Join(dir, ReportsFile))
	if err != nil {
		return nil
	}
	var rs []Record
	if json.Unmarshal(b, &rs) != nil {
		return nil
	}
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].SentAt.After(rs[j].SentAt) })
	return rs
}

// AddReport puts r first in the record in dir.
func AddReport(dir string, r Record) error {
	ReportsMu.Lock()
	defer ReportsMu.Unlock()
	return SaveReports(dir, append([]Record{r}, LoadReports(dir)...))
}

// SaveReports writes the records (a temporary file, then rename).
func SaveReports(dir string, rs []Record) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(rs, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, ReportsFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// StatusURL is the relay's status address for issue n: the report address with /report
// replaced, or "" when the relay address does not end in /report.
func StatusURL(relay string, n int, token string) string {
	base, ok := strings.CutSuffix(strings.TrimRight(relay, "/"), "/report")
	if !ok || n <= 0 || token == "" {
		return ""
	}
	return base + "/status/" + strconv.Itoa(n) + "?t=" + url.QueryEscape(token)
}

// ErrGone is the relay's 404: a wrong token, a deleted issue or an expired token.
var ErrGone = errors.New("feedback relay: no such report")

// FetchStatus asks the relay about issue n with its token. agent is "RimArcho/<version>".
func FetchStatus(ctx context.Context, relay, agent string, n int, token string) (Status, error) {
	var s Status
	if err := getStatus(ctx, StatusURL(relay, n, token), relay, agent, &s); err != nil {
		return Status{}, err
	}
	if s.State != "closed" {
		s.State = "open"
	}
	return s, nil
}

// SuspectStatus is the maintainer's verdict on a suspicious Mod report: VerdictReceived (At
// nil) until there is one, then the verdict, an optional note and when it was set.
type SuspectStatus struct {
	Verdict string     `json:"verdict"`
	Note    string     `json:"note"`
	At      *time.Time `json:"at"`
}

// SuspectStatusURL is the verdict address of report n beside the report route (SuspectURL),
// "" without one.
func SuspectStatusURL(endpoint string, n int, token string) string {
	endpoint = strings.TrimRight(endpoint, "/")
	if endpoint == "" || n <= 0 || token == "" {
		return ""
	}
	return endpoint + "/status/" + strconv.Itoa(n) + "?t=" + url.QueryEscape(token)
}

// FetchSuspectStatus asks the relay for the verdict on report n with its token. endpoint is
// the report route (SuspectURL).
func FetchSuspectStatus(ctx context.Context, endpoint, agent string, n int, token string) (SuspectStatus, error) {
	var s SuspectStatus
	if err := getStatus(ctx, SuspectStatusURL(endpoint, n, token), endpoint, agent, &s); err != nil {
		return SuspectStatus{}, err
	}
	switch s.Verdict {
	case VerdictClean, VerdictListed, VerdictUnchecked:
		if s.At == nil {
			s.Verdict = VerdictReceived
		}
	default:
		s.Verdict, s.At = VerdictReceived, nil
	}
	if s.Verdict == VerdictReceived {
		s.Note = ""
	}
	s.Note = CleanNote(s.Note)
	return s, nil
}

// getStatus reads one status answer into out: ErrGone for the relay's 404.
func getStatus(ctx context.Context, endpoint, relay, agent string, out any) error {
	u, err := url.Parse(endpoint)
	if endpoint == "" || err != nil || (u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname()))) {
		return fmt.Errorf("feedback relay address %q has no status", relay)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", agent)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusNotFound {
		return ErrGone
	}
	if res.StatusCode != http.StatusOK {
		return &RelayError{Status: res.StatusCode, Code: http.StatusText(res.StatusCode)}
	}
	return json.Unmarshal(b, out)
}

package view

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/buildinfo"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/feedback"
)

// Feedback › My reports (16 §2.14): the reports this computer sent through the relay, their
// state and the developer's replies, read back with each report's token. Checked at start and
// when the Feedback page opens, never otherwise; the setting feedback.replies turns it off.
// Any failure is quiet: the last answer stays and no dot appears for it.
// The suspicious Mod reports sent from here are in the same list with the maintainer's
// verdict (16 §4.5), read the same way; a new verdict is also said once on the status line.

// reportsMu is the record's lock, shared with app.SendSuspect's AddReport.
var reportsMu = &feedback.ReportsMu

// feedbackNow is the clock, for tests.
var feedbackNow = time.Now

// FeedbackReport is one sent report as the page shows it. ID tells reports apart (an issue
// and a suspicious Mod report may share a number). A suspicious Mod report (Kind "suspect")
// has its Workshop item, its verdict (received, clean, listed, unchecked), the maintainer's
// note and when the verdict was given; Title is the Mod's name.
type FeedbackReport struct {
	ID       string           `json:"id"`
	Kind     string           `json:"kind,omitempty"`
	Workshop string           `json:"workshop,omitempty"`
	Verdict  string           `json:"verdict,omitempty"`
	Note     string           `json:"note,omitempty"`
	At       *time.Time       `json:"at,omitempty"`
	Number   int              `json:"number"`
	Title    string           `json:"title"`
	URL      string           `json:"url,omitempty"`
	SentAt   time.Time        `json:"sentAt"`
	State    string           `json:"state"` // open, closed, or "" before the first answer
	ClosedAt *time.Time       `json:"closedAt,omitempty"`
	Replies  []feedback.Reply `json:"replies"`
	// FollowUps are the player's own additions, oldest first.
	FollowUps []feedback.FollowUp `json:"followUps,omitempty"`
	Unseen    bool                `json:"unseen"`
	LastSeen  time.Time           `json:"lastSeen"` // replies after it are new
	Gone      bool                `json:"gone,omitempty"`
}

// FeedbackReports is the My reports section.
type FeedbackReports struct {
	Checking bool             `json:"checking"` // the setting is on and there is a relay
	Off      bool             `json:"off"`      // the player turned checking off
	Failed   bool             `json:"failed"`   // the last check could not reach the relay
	Unseen   int              `json:"unseen"`
	Reports  []FeedbackReport `json:"reports"`
}

var lastCheckFailed bool

// RepliesOn reports whether RimArcho asks the relay for replies (and verdicts).
func RepliesOn(a *app.App) bool {
	return cmds.Setting(a, "feedback.replies") != "off" && (feedback.RelayURL() != "" || feedback.SuspectURL() != "")
}

// RecordFeedbackSent adds a report the relay accepted to the record. A relay without tokens
// (before replies) leaves nothing to check, so it is not recorded.
func RecordFeedbackSent(a *app.App, s feedback.Sent, title string) {
	if s.Number <= 0 || s.Token == "" {
		return
	}
	reportsMu.Lock()
	defer reportsMu.Unlock()
	rs := feedback.LoadReports(a.Home)
	rs = append([]feedback.Record{{Number: s.Number, Token: s.Token, Title: strings.TrimSpace(title), URL: s.URL, SentAt: feedbackNow().UTC(), State: "open"}}, rs...)
	_ = feedback.SaveReports(a.Home, rs)
}

// RecordProblemSent records what the relay accepted for p: a report of its own, or a
// follow-up under the report it was added to.
func RecordProblemSent(a *app.App, s feedback.Sent, p FeedbackProblem) {
	if !s.Follow {
		RecordFeedbackSent(a, s, p.TitleOrFirst())
		return
	}
	reportsMu.Lock()
	defer reportsMu.Unlock()
	rs := feedback.LoadReports(a.Home)
	for i := range rs {
		if rs[i].Kind == "" && rs[i].Number == s.Number {
			rs[i].FollowUps = append(rs[i].FollowUps, feedback.FollowUp{Body: p.Text(), CreatedAt: feedbackNow().UTC()})
			_ = feedback.SaveReports(a.Home, rs)
			return
		}
	}
}

// sentReport is the record of issue n, when it can still take a follow-up.
func sentReport(a *app.App, n int) (feedback.Record, bool) {
	reportsMu.Lock()
	defer reportsMu.Unlock()
	for _, r := range feedback.LoadReports(a.Home) {
		if r.Kind == "" && r.Number == n && r.Token != "" && !r.Gone {
			return r, true
		}
	}
	return feedback.Record{}, false
}

// CheckFeedbackReplies asks the relay about every report still due and keeps the answers.
// It returns the reports; with checking off or no relay it only reads the record.
func CheckFeedbackReplies(ctx context.Context, a *app.App) FeedbackReports {
	if !RepliesOn(a) {
		return ReadFeedbackReports(a)
	}
	reportsMu.Lock()
	rs := feedback.LoadReports(a.Home)
	reportsMu.Unlock()
	now := feedbackNow()
	relay, suspects := feedback.RelayURL(), feedback.SuspectURL()
	agent := "RimArcho/" + buildinfo.Version
	got := map[string]feedback.Status{}
	verdicts := map[string]feedback.SuspectStatus{}
	gone := map[string]bool{}
	failed := false
	for _, r := range rs {
		if !r.Due(now) {
			continue
		}
		var err error
		c, cancel := context.WithTimeout(ctx, 15*time.Second)
		if r.Kind == feedback.KindSuspect {
			if suspects == "" {
				cancel()
				continue
			}
			var v feedback.SuspectStatus
			if v, err = feedback.FetchSuspectStatus(c, suspects, agent, r.Number, r.Token); err == nil {
				verdicts[r.Key()] = v
			}
		} else {
			if relay == "" {
				cancel()
				continue
			}
			var st feedback.Status
			if st, err = feedback.FetchStatus(c, relay, agent, r.Number, r.Token); err == nil {
				got[r.Key()] = st
			}
		}
		cancel()
		switch {
		case errors.Is(err, feedback.ErrGone):
			gone[r.Key()] = true
		case err != nil:
			failed = true
		}
		if failed {
			break // the relay is down or refusing: ask again next time
		}
	}
	reportsMu.Lock()
	defer reportsMu.Unlock()
	lastCheckFailed = failed
	if len(got) > 0 || len(gone) > 0 || len(verdicts) > 0 {
		// read again: a report sent meanwhile stays
		rs = feedback.LoadReports(a.Home)
		for i := range rs {
			k := rs[i].Key()
			if st, ok := got[k]; ok {
				rs[i].State, rs[i].ClosedAt, rs[i].Replies, rs[i].CheckedAt = st.State, st.ClosedAt, st.Replies, now.UTC()
			}
			if v, ok := verdicts[k]; ok {
				rs[i].Verdict, rs[i].VerdictNote, rs[i].VerdictAt, rs[i].CheckedAt = v.Verdict, v.Note, v.At, now.UTC()
			}
			if gone[k] {
				rs[i].Gone = true
			}
		}
		_ = feedback.SaveReports(a.Home, rs)
	}
	return reportsView(a, rs)
}

// ReadFeedbackReports is the record as it is, without asking the relay.
func ReadFeedbackReports(a *app.App) FeedbackReports {
	reportsMu.Lock()
	defer reportsMu.Unlock()
	return reportsView(a, feedback.LoadReports(a.Home))
}

// SeenFeedbackReplies marks every reply shown so far as seen (the page showed them).
func SeenFeedbackReplies(a *app.App) {
	reportsMu.Lock()
	defer reportsMu.Unlock()
	rs := feedback.LoadReports(a.Home)
	changed := false
	for i := range rs {
		for _, p := range rs[i].Replies {
			if p.CreatedAt.After(rs[i].LastSeenReply) {
				rs[i].LastSeenReply, changed = p.CreatedAt, true
			}
		}
		if rs[i].Verdicted() && rs[i].VerdictAt.After(rs[i].LastSeenReply) {
			rs[i].LastSeenReply, changed = *rs[i].VerdictAt, true
		}
	}
	if changed {
		_ = feedback.SaveReports(a.Home, rs)
	}
}

func reportsView(a *app.App, rs []feedback.Record) FeedbackReports {
	on := RepliesOn(a)
	out := FeedbackReports{Checking: on, Off: cmds.Setting(a, "feedback.replies") == "off", Failed: on && lastCheckFailed, Reports: []FeedbackReport{}}
	for _, r := range rs {
		v := FeedbackReport{ID: r.Key(), Number: r.Number, Title: r.Title, URL: r.URL, SentAt: r.SentAt, State: r.State, ClosedAt: r.ClosedAt, Replies: r.Replies, FollowUps: r.FollowUps, Gone: r.Gone, LastSeen: r.LastSeenReply}
		if r.Kind == feedback.KindSuspect {
			v.Kind, v.Workshop, v.Verdict, v.URL, v.State = r.Kind, r.Workshop, feedback.VerdictReceived, "", ""
			if r.Verdicted() {
				v.Verdict, v.Note, v.At = r.Verdict, r.VerdictNote, r.VerdictAt
			}
		}
		if v.Replies == nil {
			v.Replies = []feedback.Reply{}
		}
		// the dot only for replies this check could read; with checking off, none
		v.Unseen = on && r.Unseen()
		if v.Unseen {
			out.Unseen++
		}
		out.Reports = append(out.Reports, v)
	}
	return out
}

// SuspectVerdictText is a verdict in the player's words (the page's pill and the notice).
func SuspectVerdictText(verdict string) string {
	switch verdict {
	case feedback.VerdictClean:
		return T("Checked · not malicious")
	case feedback.VerdictListed:
		return T("Malicious · on the known-bad list")
	case feedback.VerdictUnchecked:
		return T("Couldn't be checked")
	}
	return T("Received")
}

// SuspectNotice is one verdict the status line says: the sentence, and the verdict (listed
// is said as a warning).
type SuspectNotice struct {
	Text    string `json:"text"`
	Verdict string `json:"verdict"`
}

// AnnounceSuspectVerdicts is what the status line says once (16 §4.5): one sentence for each
// suspicious Mod report with a verdict the player has neither seen on the Feedback page nor
// been told, which are then marked told. Empty with checking off.
func AnnounceSuspectVerdicts(a *app.App) []SuspectNotice {
	if !RepliesOn(a) {
		return nil
	}
	reportsMu.Lock()
	defer reportsMu.Unlock()
	rs := feedback.LoadReports(a.Home)
	var out []SuspectNotice
	for i := range rs {
		if !rs[i].Announce() {
			continue
		}
		name := rs[i].Title
		if name == "" {
			name = rs[i].Workshop
		}
		out = append(out, SuspectNotice{Text: Tf("Report on %s: %s", name, SuspectVerdictText(rs[i].Verdict)), Verdict: rs[i].Verdict})
		rs[i].NotifiedAt = *rs[i].VerdictAt
	}
	if len(out) > 0 {
		_ = feedback.SaveReports(a.Home, rs)
	}
	return out
}

// FollowUpTitle is the title a follow-up about report n starts with.
func FollowUpTitle(n int, title string) string {
	if title == "" {
		return Tf("Follow-up to #%d", n)
	}
	return Tf("Follow-up to #%d: %s", n, title)
}

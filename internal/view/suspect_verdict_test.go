package view_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16SuspectVerdictBack: a suspicious Mod report comes back the way feedback replies do
// (16 §4.5, §2.14 My reports). The relay's receipt (number and token) is recorded on this
// computer under the Mod's name, from the Feedback page and the CLI alike; the reply check asks
// GET <suspect route>/status/<n>?t=<token>, sending nothing but those two; the report sits in
// My reports as "received" until the maintainer's verdict (clean, listed, unchecked) and note
// arrive. A new verdict is unseen (the Feedback dot) until the page shows it and is said once on
// the status line unless the page showed it first; a changed verdict is new again. An issue and
// a suspicious Mod report with the same number stay apart. Checking off asks nothing; a 404 is
// gone; a verdict is asked about for 30 days after it came.
func TestRule16SuspectVerdictBack(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("3004", testkit.Mod{PackageID: "tester.fixer", Name: "Fixer"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.fixer")
	e.AddEnv(false)
	e.MustRun("scan")

	var mu sync.Mutex
	verdict := map[string]any{"verdict": "received", "note": "", "at": nil}
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !strings.HasPrefix(r.UserAgent(), "RimArcho/") {
			w.WriteHeader(403)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/suspect":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "number": 4, "token": "tokS4"})
		case r.Method == http.MethodGet && r.URL.Path == "/suspect/status/4":
			asked = append(asked, r.URL.RequestURI())
			if r.URL.Query().Get("t") != "tokS4" {
				w.WriteHeader(404)
				return
			}
			_ = json.NewEncoder(w).Encode(verdict)
		case r.Method == http.MethodGet && r.URL.Path == "/status/4" && r.URL.Query().Get("t") == "tok4":
			// issue #4: open, no reply
			_ = json.NewEncoder(w).Encode(map[string]any{"state": "open", "closed_at": nil, "replies": []any{}})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", srv.URL+"/report")
	t.Setenv("RIMARCHO_SUSPECT_URL", srv.URL+"/suspect")
	set := func(v, note, at string) {
		mu.Lock()
		defer mu.Unlock()
		verdict = map[string]any{"verdict": v, "note": note, "at": at}
	}
	check := func() (view.FeedbackReports, view.FeedbackReport) {
		t.Helper()
		r := view.CheckFeedbackReplies(context.Background(), e.App)
		for _, p := range r.Reports {
			if p.ID == "s:4" {
				return r, p
			}
		}
		t.Fatalf("no suspicious Mod report in %+v", r)
		return r, view.FeedbackReport{}
	}

	// sent: the receipt is recorded, nothing else of the player's is added to it
	view.RecordFeedbackSent(e.App, feedback.Sent{Number: 4, Token: "tok4"}, "Crash")
	if _, err := view.SendSuspect(context.Background(), e.App, "pkg:tester.fixer", "a note"); err != nil {
		t.Fatal(err)
	}
	rs := feedback.LoadReports(e.App.Home)
	if len(rs) != 2 || rs[0].Kind != feedback.KindSuspect || rs[0].Number != 4 || rs[0].Token != "tokS4" || rs[0].Title != "Fixer" || rs[0].Workshop != "3004" {
		t.Fatalf("the record: %+v", rs)
	}

	// received: in My reports beside issue #4, no dot, nothing to say
	r, p := check()
	if len(r.Reports) != 2 || p.Verdict != feedback.VerdictReceived || p.Unseen || r.Unseen != 0 || p.Kind != "suspect" || p.Title != "Fixer" || p.Workshop != "3004" {
		t.Fatalf("received: %+v %+v", r, p)
	}
	if n := view.AnnounceSuspectVerdicts(e.App); len(n) != 0 {
		t.Fatalf("received is no news: %q", n)
	}
	for _, u := range asked {
		if u != "/suspect/status/4?t=tokS4" {
			t.Fatalf("the check sent more than the number and token: %s", u)
		}
	}

	// a verdict: the dot, and one notice
	set("clean", "checked in a VM: \u0007it only reads its settings", "2026-12-10T09:00:00Z")
	r, p = check()
	if p.Verdict != "clean" || p.Note != "checked in a VM: it only reads its settings" || p.At == nil || !p.Unseen || r.Unseen != 1 {
		t.Fatalf("clean: %+v", p)
	}
	if n := view.AnnounceSuspectVerdicts(e.App); len(n) != 1 || n[0].Text != "your report on Fixer: checked: not malicious" || n[0].Verdict != "clean" {
		t.Fatalf("notice %q", n)
	}
	if n := view.AnnounceSuspectVerdicts(e.App); len(n) != 0 {
		t.Fatalf("said twice: %q", n)
	}
	if r := view.ReadFeedbackReports(e.App); r.Unseen != 1 {
		t.Fatalf("the notice does not take the dot: %+v", r)
	}
	view.SeenFeedbackReplies(e.App)
	if r := view.ReadFeedbackReports(e.App); r.Unseen != 0 {
		t.Fatalf("seen: %+v", r)
	}

	// changed: new again
	set("listed", "", "2026-12-11T09:00:00Z")
	if _, p = check(); p.Verdict != "listed" || p.Note != "" || !p.Unseen {
		t.Fatalf("listed: %+v", p)
	}
	if n := view.AnnounceSuspectVerdicts(e.App); len(n) != 1 || !strings.Contains(n[0].Text, "known-bad list") {
		t.Fatalf("notice %q", n)
	}

	// shown on the page first: no notice
	set("unchecked", "", "2026-12-12T09:00:00Z")
	if _, p = check(); p.Verdict != "unchecked" || view.SuspectVerdictText(p.Verdict) != "could not be checked" {
		t.Fatalf("unchecked: %+v", p)
	}
	view.SeenFeedbackReplies(e.App)
	if n := view.AnnounceSuspectVerdicts(e.App); len(n) != 0 {
		t.Fatalf("the page showed it: %q", n)
	}

	// checking off: nothing asked, nothing said
	e.MustRun("config", "set", "feedback.replies", "off")
	n := len(asked)
	set("clean", "", "2026-12-13T09:00:00Z")
	view.CheckFeedbackReplies(context.Background(), e.App)
	if len(asked) != n || view.AnnounceSuspectVerdicts(e.App) != nil {
		t.Fatal("checking off asked the relay or said something")
	}
	e.MustRun("config", "set", "feedback.replies", "on")

	// the CLI's send is recorded too
	e.MustRun("security", "report", "pkg:tester.fixer", "--send")
	if rs := feedback.LoadReports(e.App.Home); len(rs) != 3 || rs[0].Kind != feedback.KindSuspect {
		t.Fatalf("the CLI's send: %+v", rs)
	}
	b, _ := os.ReadFile(filepath.Join(e.App.Home, feedback.ReportsFile))
	for _, never := range []string{e.Game, "a note", "tester.fixer"} {
		if strings.Contains(string(b), never) {
			t.Fatalf("the record holds %q", never)
		}
	}

	// gone: the relay no longer knows the token
	set("clean", "", "2026-12-13T09:00:00Z")
	rs = feedback.LoadReports(e.App.Home)
	for i := range rs {
		if rs[i].Kind == feedback.KindSuspect {
			rs[i].Token = "expired-token-xx"
		}
	}
	if err := feedback.SaveReports(e.App.Home, rs); err != nil {
		t.Fatal(err)
	}
	if _, p = check(); !p.Gone {
		t.Fatalf("gone: %+v", p)
	}

	// asked about for 30 days after a verdict came
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	recent, old := now.Add(-29*24*time.Hour), now.Add(-31*24*time.Hour)
	for _, c := range []struct {
		r    feedback.Record
		want bool
	}{
		{feedback.Record{Kind: feedback.KindSuspect, Token: "t", Verdict: "received"}, true},
		{feedback.Record{Kind: feedback.KindSuspect, Token: "t", Verdict: "clean", VerdictAt: &recent}, true},
		{feedback.Record{Kind: feedback.KindSuspect, Token: "t", Verdict: "clean", VerdictAt: &old}, false},
	} {
		if got := c.r.Due(now); got != c.want {
			t.Errorf("%+v: due %v, want %v", c.r, got, c.want)
		}
	}
	if u := feedback.SuspectStatusURL("https://relay.example/suspect", 9, "a b"); u != "https://relay.example/suspect/status/9?t=a+b" {
		t.Errorf("status URL %q", u)
	}
}

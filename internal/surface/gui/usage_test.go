//go:build windows || cgo

package gui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// asciiWords is a run of English words left in a translated line.
var asciiWords = regexp.MustCompile(`[A-Za-z]{3,} [A-Za-z]{3,}`)

// 16 §2.14 "Usage count": Settings › accounts and network › privacy's "what the relay holds",
// "delete my data" and "new ID" run usage held, forget and reset-id, and the status line
// reads in the interface language (VM round 2026-12-06 V3, bugs 1 and 4).
func TestPrivacyIDActions(t *testing.T) {
	var got []string
	down := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.URL.Path+" "+string(b))
		if down {
			http.Error(w, `{"error":"unavailable"}`, http.StatusServiceUnavailable)
			return
		}
		if r.URL.Path == "/mine" {
			w.Write([]byte(`{"days":2,"first":"2026-12-05","last":"2026-12-06","facts":1,"retention_days":180,"rows":["2026-12-06 gui","2026-12-05 gui"]}`))
			return
		}
		w.Write([]byte(`{"deleted":3}`))
	}))
	defer srv.Close()
	t.Setenv("RIMARCHO_USAGE_PING", srv.URL+"/ping")
	e := testkit.New(t)
	api := NewAPI(e.App, nil)
	t.Cleanup(api.Close)
	id := e.App.UsageID()
	run := func(lang string, argv ...string) string {
		t.Helper()
		view.SetLang(lang)
		defer view.SetLang("en")
		out, err := api.ApplySetting(argv, "")
		if err != nil {
			t.Fatalf("%s %v: %v", lang, argv, err)
		}
		return out[0]
	}
	for _, lang := range []string{"en", "zh", "ja", "ko", "ru"} {
		line := run(lang, "usage", "held")
		if !strings.Contains(line, "2026-12-05") || !strings.Contains(line, "180") || lang != "en" && asciiWords.MatchString(line) {
			t.Errorf("%s held: %q", lang, line)
		}
	}
	if line := run("zh", "usage", "forget"); !strings.Contains(line, "3") || asciiWords.MatchString(line) {
		t.Errorf("zh forget: %q", line)
	}
	forgot := e.App.UsageID()
	if forgot == id {
		t.Fatal("forget kept the ID")
	}
	if got[len(got)-1] != `/forget {"id":"`+id+`"}` {
		t.Fatalf("relay calls: %v", got)
	}
	if line := run("zh", "usage", "reset-id"); asciiWords.MatchString(line) || e.App.UsageID() == forgot || !strings.Contains(line, e.App.UsageID()) {
		t.Errorf("zh reset-id: %q", line)
	}
	// a relay that answers nothing useful: the failure reads in the interface language too
	down = true
	view.SetLang("zh")
	defer view.SetLang("en")
	_, err := api.ApplySetting([]string{"usage", "held"}, "")
	if err == nil || !strings.Contains(err.Error(), "503") || strings.Contains(err.Error(), "could not ask") {
		t.Errorf("zh failure: %v", err)
	}
	// nothing listening: the cause stays in parentheses, the sentence is the interface's
	t.Setenv("RIMARCHO_USAGE_PING", "http://127.0.0.1:1/ping")
	_, err = api.ApplySetting([]string{"usage", "held"}, "")
	head, _, _ := strings.Cut(view.T("could not reach the feedback relay (%s); try again later"), "%s")
	if err == nil || asciiWords.MatchString(head) || !strings.HasPrefix(err.Error(), head) || strings.Contains(err.Error(), "Post ") {
		t.Errorf("zh unreachable: %v", err)
	}
	t.Setenv("RIMARCHO_USAGE_PING", "off")
	_, err = api.ApplySetting([]string{"usage", "forget"}, "")
	if err == nil || asciiWords.MatchString(err.Error()) {
		t.Errorf("zh without a relay: %v", err)
	}
}

package tui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/feedback"
)

// 16 §2.14 "My reports": the TUI records the reports it sends (so the window can show their
// replies), but shows no replies itself yet.
func TestRule16214TuiRecordsReports(t *testing.T) {
	e, _ := fixture(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got map[string]any
		_ = json.NewDecoder(r.Body).Decode(&got)
		fmt.Fprint(w, `{"number":7,"url":"https://github.com/ToumanLin/RimArcho/issues/7","token":"tok7"}`)
	}))
	defer srv.Close()
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", srv.URL+"/report")
	m := New(Options{App: e.App}).(*model)
	m.Init()
	m.panel = nil
	m.palRun("feedback")(m)
	m.panelKey("6")
	m.panelKey("s")
	for _, typed := range []string{"on load", "Crash"} {
		m.prompt.submit(m, typed)
	}
	m.update(m.prompt.submit(m, "")())
	rs := feedback.LoadReports(e.App.Home)
	if len(rs) != 1 || rs[0].Number != 7 || rs[0].Title != "Crash" {
		t.Fatalf("records: %+v", rs)
	}
	m.panel = nil
	m.palRun("feedback")(m)
	if text := strings.ToLower(strings.Join(m.panel.lines, "\n")); strings.Contains(text, "reply") || strings.Contains(text, "replies") {
		t.Fatalf("the TUI shows replies:\n%s", text)
	}
}

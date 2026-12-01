//go:build windows || cgo

package gui

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// The window's card for a player whose "always send" was for other fields: closing it
// sends nothing, send sends once, always send also stores the current version (16 §2.14
// "Slow checks").
func TestSlowCheckCardAnswers(t *testing.T) {
	for _, c := range []struct {
		name   string
		answer func(*API) string
		sent   int
		stored string
	}{
		{"close", func(s *API) string { s.SlowCheckDismiss(); return "" }, 0, "always"},
		{"send", func(s *API) string { return s.SlowCheckSend(false) }, 1, "always"},
		{"always send", func(s *API) string { return s.SlowCheckSend(true) }, 1, fmt.Sprintf("always:%d", feedback.TimingsSet)},
	} {
		var bodies []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			b, _ := io.ReadAll(q.Body)
			bodies = append(bodies, string(b))
			w.Write([]byte(`{"ok":true}`))
		}))
		t.Setenv("RIMARCHO_FEEDBACK_RELAY", srv.URL+"/report")
		e := testkit.New(t)
		e.App.Ops.SetOrigin(oplog.GUI)
		if err := e.App.Store.SetMeta("cfg:feedback.timings", "always"); err != nil {
			t.Fatal(err)
		}
		began := time.Now().Add(-time.Minute)
		e.App.Ops.Now = func() time.Time { return began }
		p := app.CheckPhases{Game: "1.6", Active: 3, Total: 4}
		p.Add("defs", 40000)
		e.App.Ops.Begin(oplog.Row{Op: oplog.Check}).End(oplog.OK, p.Detail())
		s := &API{a: e.App}
		s.offerSlowCheck(&app.CheckClock{Began: began})
		preview := s.slowCheck
		if preview == "" {
			t.Fatalf("%s: no prompt", c.name)
		}
		if msg := c.answer(s); msg != "" {
			t.Errorf("%s: %s", c.name, msg)
		}
		srv.Close() // waits for what is on its way
		if len(bodies) != c.sent || c.sent == 1 && bodies[0] != preview {
			t.Errorf("%s: sent %q", c.name, bodies)
		}
		want := "ask"
		if c.stored != "always" {
			want = "always"
		}
		if got := e.App.Store.Meta("cfg:feedback.timings"); got != c.stored || cmds.Setting(e.App, "feedback.timings") != want {
			t.Errorf("%s: stored %q, applies as %q", c.name, got, cmds.Setting(e.App, "feedback.timings"))
		}
	}
}

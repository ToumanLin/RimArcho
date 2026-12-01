package view

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// consentEnv is a home whose last check was slow, a local relay that counts what it
// receives, and a check.
func consentEnv(t *testing.T) (e *testkit.Env, sent *atomic.Int32, check func() *SlowCheck) {
	sent = new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		io.Copy(io.Discard, q.Body)
		sent.Add(1)
		w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", srv.URL+"/report")
	e = testkit.New(t)
	e.App.Ops.SetOrigin(oplog.GUI)
	began := e.App.Now()
	p := app.CheckPhases{Game: "1.6", Active: 300, Total: 1300}
	p.Add("defs", 40000)
	e.App.Ops.Begin(oplog.Row{Op: oplog.Check}).End(oplog.OK, p.Detail())
	return e, sent, func() *SlowCheck { return SlowCheckOf(e.App, &app.CheckClock{Began: began}, time.Minute) }
}

func settingsValue(t *testing.T, e *testkit.Env) string {
	t.Helper()
	for _, g := range SettingSections(SettingsPage(e.App, nil)) {
		for _, it := range g.Items {
			if it.Key == "feedback.timings" {
				return it.Value
			}
		}
	}
	t.Fatal("Settings has no feedback.timings")
	return ""
}

// An always given for other fields asks with the whole preview and sends nothing; the
// 24 hours hold, and closing the prompt leaves ask (16 §2.14 "Slow checks").
func TestSlowCheckOldAlwaysAsks(t *testing.T) {
	for _, old := range []string{"always", fmt.Sprintf("always:%d", feedback.TimingsSet-1), "always:"} {
		e, sent, check := consentEnv(t)
		if err := e.App.Store.SetMeta("cfg:feedback.timings", old); err != nil {
			t.Fatal(err)
		}
		if got := settingsValue(t, e); got != "ask" {
			t.Errorf("%q: Settings shows %q", old, got)
		}
		p := check()
		if p == nil || p.Preview == "" {
			t.Fatalf("%q: no prompt", old)
		}
		if check() != nil {
			t.Errorf("%q: a second prompt within a day", old)
		}
		time.Sleep(100 * time.Millisecond) // a send would be in the background
		if n := sent.Load(); n != 0 || cmds.Setting(e.App, "feedback.timings") != "ask" {
			t.Errorf("%q: %d sent, the setting is %q", old, n, cmds.Setting(e.App, "feedback.timings"))
		}
		// send: that one report, and ask stays
		if err := SendSlowCheck(e.App, p.Preview); err != nil || sent.Load() != 1 {
			t.Errorf("%q: send: %v, %d sent", old, err, sent.Load())
		}
		if got := settingsValue(t, e); got != "ask" {
			t.Errorf("%q: after send Settings shows %q", old, got)
		}
		if err := e.App.Store.SetMeta(slowCheckMeta, ""); err != nil {
			t.Fatal(err)
		}
		if check() == nil {
			t.Errorf("%q: no prompt the next day after send", old)
		}
		// always send: with the current version
		if err := AlwaysSendSlowChecks(e.App); err != nil {
			t.Fatal(err)
		}
		if got := e.App.Store.Meta("cfg:feedback.timings"); got != fmt.Sprintf("always:%d", feedback.TimingsSet) || settingsValue(t, e) != "always" {
			t.Errorf("%q: always send stored %q, Settings shows %q", old, got, settingsValue(t, e))
		}
	}
}

// The setting is read again just before an automatic send: whatever it changed to after
// SlowCheckOf counts. Unchanged, the report goes.
func TestSlowCheckAutoSendReadsAgain(t *testing.T) {
	e, sent, _ := consentEnv(t)
	for _, v := range []string{"off", "ask", "always", fmt.Sprintf("always:%d", feedback.TimingsSet+1)} {
		e.MustRun("config", "set", "feedback.timings", "always")
		if err := e.App.Store.SetMeta("cfg:feedback.timings", v); err != nil {
			t.Fatal(err)
		}
		if autoSendSlowCheck(e.App, "{}"); sent.Load() != 0 {
			t.Fatalf("sent after the setting became %q", v)
		}
	}
	e.MustRun("config", "set", "feedback.timings", "always")
	if autoSendSlowCheck(e.App, "{}"); sent.Load() != 1 {
		t.Fatalf("%d sent with a valid always", sent.Load())
	}
}

// The choice in Settings (both interfaces run its command) stores the version too.
func TestSettingsAlwaysSend(t *testing.T) {
	e, sent, check := consentEnv(t)
	for _, g := range SettingSections(SettingsPage(e.App, nil)) {
		for _, it := range g.Items {
			if it.Key == "feedback.timings" {
				argv := append([]string(nil), it.Argv...)
				argv[len(argv)-1] = "always"
				e.MustRun(argv...)
			}
		}
	}
	if got := e.App.Store.Meta("cfg:feedback.timings"); got != fmt.Sprintf("always:%d", feedback.TimingsSet) {
		t.Fatalf("stored %q", got)
	}
	if check() != nil {
		t.Fatal("a prompt with a valid always")
	}
	for until := time.Now().Add(5 * time.Second); sent.Load() == 0 && time.Now().Before(until); {
		time.Sleep(10 * time.Millisecond)
	}
	if sent.Load() != 1 {
		t.Fatal("a valid always did not send")
	}
}

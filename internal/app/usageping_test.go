package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func TestUsagePingSharesFallbackChoice(t *testing.T) {
	e := testkit.New(t)
	e.App.SelfVersion = "1.2.0"
	t.Setenv("RIMARCHO_USAGE_PING", "http://127.0.0.1:1/ping")
	e.MustRun("config", "set", "usage.ping", "off")
	e.MustRun("config", "set", "network.fallback", "on")
	if !e.App.UsagePingDue("gui") || e.App.FactsChosen() {
		t.Fatal("On must enable daily count without a fallback; Mod facts are separate")
	}
	e.MustRun("config", "set", "facts.share", "on")
	e.MustRun("config", "set", "network.fallback", "off")
	if e.App.UsagePingDue("gui") || !e.App.FactsChosen() {
		t.Fatal("Off must stop the count without revoking Mod facts")
	}
}

// pingRelay is a stand-in for the relay's /ping route: it keeps each body and answers status.
type pingRelay struct {
	mu     sync.Mutex
	bodies []string
	agents []string
	status int
}

func (p *pingRelay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.bodies = append(p.bodies, string(b))
	p.agents = append(p.agents, r.Header.Get("User-Agent"))
	w.WriteHeader(p.status)
}

func (p *pingRelay) last(t *testing.T) feedback.Ping {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	var out feedback.Ping
	if err := json.Unmarshal([]byte(p.bodies[len(p.bodies)-1]), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (p *pingRelay) count() int { p.mu.Lock(); defer p.mu.Unlock(); return len(p.bodies) }

// 16 §2.14 "Usage count", 16 §2.16.1 A17.
func TestUsagePingSchedule(t *testing.T) {
	relay := &pingRelay{status: http.StatusNoContent}
	srv := httptest.NewServer(relay)
	defer srv.Close()
	t.Setenv("RIMARCHO_USAGE_PING", srv.URL+"/ping")
	e := testkit.New(t)
	e.App.SelfVersion = "1.2.0"
	ctx := context.Background()

	// nothing before the player chose
	if e.App.UsagePingDue("gui") {
		t.Fatal("due before a choice")
	}

	e.MustRun("config", "set", "usage.ping", "on")
	if e.App.UsagePingDue("cli") || e.App.UsagePingDue("mcp") {
		t.Fatal("an agent surface may send")
	}
	sent, err := e.App.SendUsagePing(ctx, "gui")
	if !sent || err != nil || relay.count() != 1 {
		t.Fatal(sent, err, relay.count())
	}
	p := relay.last(t)
	id := e.App.UsageID()
	if p.Kind != "ping" || p.ID != id || !feedback.ValidID(id) || p.App != "1.2.0" || p.Build != "stable" || p.Surface != "gui" || p.Lang == "" {
		t.Fatalf("%+v", p)
	}
	if relay.agents[0] != "RimArcho/1.2.0" {
		t.Fatal(relay.agents[0])
	}
	// once a UTC day, also from a second window
	other, err := e.App.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if sent, _ := other.SendUsagePing(ctx, "tui"); sent || relay.count() != 1 {
		t.Fatal("twice in a day")
	}

	// the next day, the same ID; a second window reads the same ID
	e.Advance(24 * time.Hour)
	if sent, err := e.App.SendUsagePing(ctx, "tui"); !sent || err != nil {
		t.Fatal(sent, err)
	}
	if p = relay.last(t); p.ID != id || p.Surface != "tui" || other.UsageID() != id {
		t.Fatalf("%+v", p)
	}

	// a failure tries again an hour later, three times a day at most
	e.Advance(24 * time.Hour)
	relay.status = http.StatusServiceUnavailable
	for i := range 3 {
		if sent, err := e.App.SendUsagePing(ctx, "gui"); sent || !errors.Is(err, feedback.ErrPingRetry) {
			t.Fatal(i, sent, err)
		}
		if e.App.UsagePingDue("gui") {
			t.Fatal("retry before an hour")
		}
		e.Advance(time.Hour)
	}
	if e.App.UsagePingDue("gui") {
		t.Fatal("a fourth try today")
	}
	// a refusal ends the day at once; the next day counts the gap from the last count
	e.Advance(24 * time.Hour)
	relay.status = http.StatusNotFound
	if sent, _ := e.App.SendUsagePing(ctx, "gui"); sent || e.App.UsagePingDue("gui") {
		t.Fatal("after a refusal")
	}
	e.Advance(24 * time.Hour)
	relay.status = http.StatusNoContent
	if sent, err := e.App.SendUsagePing(ctx, "gui"); !sent || err != nil {
		t.Fatal(sent, err)
	}
	// a reset gives a new ID, and today may count under it
	newID, err := e.App.ResetUsageID()
	if err != nil || newID == id || !feedback.ValidID(newID) || e.App.UsageID() != newID || !e.App.UsagePingDue("gui") {
		t.Fatal(newID, err)
	}
	if sent, _ := e.App.SendUsagePing(ctx, "gui"); !sent || relay.last(t).ID != newID {
		t.Fatal("after a reset")
	}

	// off, automatic checks off and development builds send nothing
	e.Advance(24 * time.Hour)
	e.MustRun("config", "set", "updates.auto", "off")
	if e.App.UsagePingDue("gui") {
		t.Fatal("with automatic checks off")
	}
	e.MustRun("config", "set", "updates.auto", "on")
	e.App.SelfVersion = "dev"
	if e.App.UsagePingDue("gui") {
		t.Fatal("a development build")
	}
	e.App.SelfVersion = "1.2.0"
	e.MustRun("config", "set", "usage.ping", "off")
	if e.App.UsagePingDue("gui") {
		t.Fatal("after no")
	}
	// a yes for older kinds of data is not a yes: nothing is sent
	if err := e.App.Store.SetMeta("cfg:usage.ping", "on:0"); err != nil {
		t.Fatal(err)
	}
	if e.App.UsagePingDue("gui") {
		t.Fatal("an old yes")
	}
	if got := e.App.UsagePingState(); got.First == "" || got.Last == "" {
		t.Fatalf("%+v", got)
	}
}

// "what the relay holds" and "delete my data" send only the ID; delete takes a new ID.
func TestUsageHeldAndForget(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.URL.Path+" "+string(b))
		if r.URL.Path == "/mine" {
			w.Write([]byte(`{"days":1,"first":"2026-12-05","last":"2026-12-05","facts":0,"retention_days":180,"rows":[]}`))
			return
		}
		w.Write([]byte(`{"deleted":1}`))
	}))
	defer srv.Close()
	t.Setenv("RIMARCHO_USAGE_PING", srv.URL+"/ping")
	e := testkit.New(t)
	id := e.App.UsageID()
	if h, err := e.App.UsageHeld(context.Background()); err != nil || h.Days != 1 {
		t.Fatal(h, err)
	}
	if n, err := e.App.ForgetUsageData(context.Background()); err != nil || n != 1 || e.App.UsageID() == id {
		t.Fatal(n, err)
	}
	want := `{"id":"` + id + `"}`
	if len(got) != 2 || got[0] != "/mine "+want || got[1] != "/forget "+want {
		t.Fatal(got)
	}
}

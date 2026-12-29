package app

import (
	"strings"
	"testing"
)

// TestRule11GameConnectorVersions: only numbered public releases and the
// public/test channels are offered; partial progress is never success (11 §3).
func TestRule11GameConnectorVersions(t *testing.T) {
	rows := gameCatalog([]byte(`{"stage":"branch","name":"version-1.5"}
{"stage":"branch","name":"version-1.6.4633"}
{"stage":"branch","name":"version-1.6.4633"}
{"stage":"branch","name":"../not-a-version"}
{"stage":"branch","name":"public"}
{"stage":"branch","name":"unstable"}`))
	if len(rows) != 4 || rows[0].Name != "public" || rows[1].Version != "1.6" || rows[3].Name != "unstable" {
		t.Fatal(rows)
	}
	var track gameProgress
	track.observe(connectorEvent{Stage: "plan", Bytes: 10})
	track.observe(connectorEvent{Stage: "progress", Received: 2, Reused: 6})
	if track.complete || track.p.Percent != 80 {
		t.Fatal(track.p)
	}
	track.observe(connectorEvent{Stage: "game-complete", Received: 4, Reused: 6})
	if !track.complete {
		t.Fatal("verified game not recognized")
	}
}

// TestRule11GameResume: each new plan counts files once, network totals span
// attempts, and a heartbeat is not a completion receipt (11 §3).
func TestRule11GameResume(t *testing.T) {
	var g gameProgress
	for _, raw := range []string{
		`{"stage":"plan","bytes":100}`,
		`{"stage":"progress","received":60}`,
		`{"stage":"reconnect"}`,
		`{"stage":"activity"}`,
		`{"stage":"plan","bytes":100}`,
		`{"stage":"progress","received":0,"receivedTotal":60,"reused":60}`,
		`{"stage":"progress","received":0,"receivedTotal":60,"reused":60}`,
	} {
		var ev connectorEvent
		if err := decodeConnectorEvent([]byte(raw), &ev); err != nil {
			t.Fatal(err)
		}
		g.observe(ev)
	}
	if g.p.Done != 60 || g.p.Percent != 60 || g.received != 60 || g.complete {
		t.Fatal(g)
	}
	g.observe(connectorEvent{Stage: "game-complete", Received: 40, ReceivedTotal: 100, Reused: 60})
	if !g.complete || g.received != 100 || g.p.Done != 100 {
		t.Fatal(g)
	}
}

// TestRule11GameFailure: only recognized install failures can supply
// specific advice, never arbitrary helper text (11 §3).
func TestRule11GameFailure(t *testing.T) {
	for detail, want := range map[string]string{
		"Not enough disk space": "Free up space",
		"Different revision":    "empty folder",
		"private path":          "",
	} {
		var g gameProgress
		var ev connectorEvent
		if err := decodeConnectorEvent([]byte(`{"stage":"stopped","reason":"InvalidDataException","detail":"`+detail+`"}`), &ev); err != nil {
			t.Fatal(err)
		}
		g.observe(ev)
		if want == "" && g.failure != nil || want != "" && (g.failure == nil || !strings.Contains(g.failure.Why(), want)) {
			t.Fatalf("%s: %v", detail, g.failure)
		}
		g.observe(connectorEvent{Stage: "reconnect"})
		if g.failure != nil {
			t.Fatal("stale failure after reconnect")
		}
	}
}

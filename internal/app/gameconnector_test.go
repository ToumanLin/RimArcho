package app

import "testing"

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

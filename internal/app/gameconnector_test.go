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
	partial := `{"stage":"plan","bytes":10}
{"stage":"progress","received":2,"reused":6}
`
	var last DownloadProgress
	if readGameProgress(strings.NewReader(partial), func(p DownloadProgress) { last = p }) || last.Percent != 80 {
		t.Fatal(last)
	}
	if !readGameProgress(strings.NewReader(partial+`{"stage":"game-complete","received":4,"reused":6}`), nil) {
		t.Fatal("verified game not recognized")
	}
}

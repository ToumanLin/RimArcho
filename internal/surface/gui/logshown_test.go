//go:build windows || cgo

package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A click on the game log page reads the cluster from the analysis the page shows, so a log
// the game keeps writing is not analysed again per click (16 §2.10), and the evidence agrees
// with the row; leaving the page lets the next read see the file as it is.
func TestLogClusterReadsTheShownAnalysis(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	path := filepath.Join(e.UserData, "Player.log")
	entry := "NullReferenceException: fixture breaks\n  at Fixture.Tick ()\n\n"
	e.WriteFile(path, "RimWorld 1.6.4633 rev1261\n"+entry)
	p, err := api.LogPage("")
	if err != nil || len(p.Rows) != 1 {
		t.Fatalf("page: %+v, %v", p, err)
	}
	id := p.Rows[0].Cluster
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(entry + entry); err != nil {
		t.Fatal(err)
	}
	f.Close()
	lines, err := api.LogCluster(p.Path, id)
	if err != nil || len(lines) == 0 || !strings.Contains(lines[0], " x1") {
		t.Fatalf("the shown analysis: %q, %v", lines, err)
	}
	api.Leave("log")
	lines, err = api.LogCluster(p.Path, id)
	if err != nil || len(lines) == 0 || !strings.Contains(lines[0], " x3") {
		t.Fatalf("after leaving the page: %q, %v", lines, err)
	}
}

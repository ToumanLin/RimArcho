package view

import (
	"encoding/json"
	"testing"
)

// The Monitor tab's refresh sends new counts and new entries only (16 §2.10); a section that
// changed otherwise is sent whole, and applying a delta gives the new section.
func TestDiffMonitor(t *testing.T) {
	entry := func(key, text string, n int) MonitorEntry {
		return MonitorEntry{Key: key, Text: text, Spans: []TextSpan{{T: text}}, Level: "error", Count: n}
	}
	old := &MonitorLog{Title: "Archo Monitor", Label: "ArchoMonitor.log", Path: "p", Facts: "since 10:00", Running: true, Errors: 2,
		Entries: []MonitorEntry{entry("a", "A", 1), entry("b", "B", 5)}}
	cur := &MonitorLog{Title: "Archo Monitor", Label: "ArchoMonitor.log", Path: "p", Facts: "since 10:00", Running: true, Errors: 3,
		Entries: []MonitorEntry{entry("a", "A", 1), entry("b", "B", 25), entry("c", "C", 1)}}
	d, ok := DiffMonitor(old, cur)
	if !ok || d.Same || len(d.Counts) != 1 || d.Counts[1] != 25 || len(d.Add) != 1 || d.Add[0].Key != "c" || d.Errors != 3 {
		t.Fatalf("delta %+v ok %v", d, ok)
	}
	// the page applies it (screens.js logLive) and has the new section
	got := *old
	got.Entries = append([]MonitorEntry(nil), old.Entries...)
	for i, n := range d.Counts {
		got.Entries[i].Count = n
	}
	got.Entries = append(got.Entries, d.Add...)
	got.Facts, got.Running, got.Errors, got.Warnings = d.Facts, d.Running, d.Errors, d.Warnings
	a, _ := json.Marshal(&got)
	b, _ := json.Marshal(cur)
	if string(a) != string(b) {
		t.Fatalf("applied:\n%s\nwant:\n%s", a, b)
	}
	if d, ok := DiffMonitor(cur, cur); !ok || !d.Same {
		t.Fatalf("unchanged: %+v %v", d, ok)
	}
	// an entry's text changed (a phase separator moved, another file): the whole section
	moved := *cur
	moved.Entries = append([]MonitorEntry(nil), cur.Entries...)
	moved.Entries[0].PhaseStart = "play"
	if _, ok := DiffMonitor(cur, &moved); ok {
		t.Fatal("a changed entry was sent as a delta")
	}
	other := *cur
	other.Path = "q"
	if _, ok := DiffMonitor(cur, &other); ok {
		t.Fatal("another file was sent as a delta")
	}
	if _, ok := DiffMonitor(cur, old); ok {
		t.Fatal("fewer entries were sent as a delta")
	}
}

//go:build windows || cgo

package gui

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSaveNameEnding: 16 §2.17: a name typed into the save dialog without its ending gets it
// (GTK adds none), an ending the player typed stays, and a file the dialog did not ask about is
// never replaced.
func TestSaveNameEnding(t *testing.T) {
	dir := t.TempDir()
	at := func(n string) string { return filepath.Join(dir, n) }
	for in, want := range map[string]string{
		"list": "list.archolist", "for 1.6": "for 1.6.archolist", "list.archolist": "list.archolist",
		"List.ARCHOLIST": "List.ARCHOLIST", "list.xml": "list.xml",
	} {
		if got, err := withEnding(at(in), "*.archolist"); err != nil || got != at(want) {
			t.Errorf("%s: %s, %v; want %s", in, got, err, want)
		}
	}
	if err := os.WriteFile(at("old.archolist"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := withEnding(at("old"), "*.archolist"); err == nil {
		t.Errorf("%s would be replaced without a question", got)
	}
}

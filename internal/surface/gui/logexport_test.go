//go:build windows || cgo

package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// savingNative is a window whose save dialog returns picked.
type savingNative struct {
	selectionNative
	name    string
	filters [][2]string
}

func (n *savingNative) saveFile(_ string, name string, filters [][2]string) (string, error) {
	n.name, n.filters = name, filters
	return n.picked, nil
}

// 16 §2.10, 02 §1 (issue #66): export as .txt writes the selected entries' log text to the
// file picked in the save dialog, offered as <log name>-entries.txt with a .txt filter, in
// CRLF lines, and says how many entries went where; a cancelled dialog writes nothing and
// outside the window there is no dialog to write through.
func TestRule1610ExportLogText(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	if _, err := api.ExportLogText("ArchoMonitor.log", "x", 1); err == nil {
		t.Fatal("no window: want an error, not a write")
	}
	file := filepath.Join(e.Root, "out", "picked")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	n := &savingNative{}
	api.x.native = n
	if got, err := api.ExportLogText("C:/x/ArchoMonitor.log", "a", 1); got != "" || err != nil {
		t.Fatalf("cancelled: %q %v", got, err)
	}
	n.picked = file
	got, err := api.ExportLogText("C:/x/ArchoMonitor.log", "10:05:00\nplay 1\r\n\n10:06:00\nplay 2", 2)
	if err != nil {
		t.Fatal(err)
	}
	if n.name != "ArchoMonitor-entries.txt" || len(n.filters) == 0 || n.filters[0][1] != "*.txt" {
		t.Errorf("dialog: %q %v", n.name, n.filters)
	}
	if want := view.Tf("exported %d entries to %s", 2, file+".txt"); got != want {
		t.Errorf("said %q, want %q", got, want)
	}
	b, err := os.ReadFile(file + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "10:05:00\r\nplay 1\r\n\r\n10:06:00\r\nplay 2" {
		t.Errorf("file %q", b)
	}
	if strings.Contains(string(b), "\r\r") {
		t.Error("doubled CR")
	}
}

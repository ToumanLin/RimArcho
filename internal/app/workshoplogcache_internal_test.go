package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A preview of a selection asks about Steam's Workshop log once per copy: the log is read
// again only once Steam has written to it (its size or time changed).
func TestWorkshopLogReadOncePerChange(t *testing.T) {
	t.Parallel()
	steam := t.TempDir()
	log := filepath.Join(steam, "logs", "workshop_log.txt")
	if err := os.MkdirAll(filepath.Dir(log), 0o755); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour)
	line := "[" + at.Format("2006-01-02 15:04:05") + "] Download item 8100 result : Access Denied\n"
	if err := os.WriteFile(log, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &App{SteamClientRoots: func() []string { return []string{steam} }}
	since := time.Now().Add(-resubscribeDeniedWindow)
	if !a.steamDownloadDenied([]string{"8100"}, since)["8100"] {
		t.Fatal("not read")
	}
	fi, _ := os.Stat(log)
	// same size and time, other bytes: a second ask does not read the file
	if err := os.WriteFile(log, []byte(strings.Repeat("x", len(line))), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(log, fi.ModTime(), fi.ModTime())
	if !a.steamDownloadDenied([]string{"8100"}, since)["8100"] {
		t.Fatal("read again though unchanged")
	}
	// Steam wrote: read again
	ok := strings.Replace(line, "Access Denied", "OK", 1)
	if err := os.WriteFile(log, []byte(line+ok), 0o644); err != nil {
		t.Fatal(err)
	}
	if a.steamDownloadDenied([]string{"8100"}, since)["8100"] {
		t.Fatal("a change was not read")
	}
}

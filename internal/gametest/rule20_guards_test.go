package gametest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 20 §2 "Saves and ticks": every run's Prefs.xml has a 1280×720 window, runs in the
// background, never pauses on load, on errors or automatically, and is English with no sound.
func TestRule20RunPreferencesContents(t *testing.T) {
	data := t.TempDir()
	if err := os.MkdirAll(filepath.Join(data, "Config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeRunPreferences(data, false, 0, ""); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(data, "Config", "Prefs.xml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"<screenWidth>1280</screenWidth>", "<screenHeight>720</screenHeight>", "<fullscreen>False</fullscreen>",
		"<runInBackground>True</runInBackground>", "<pauseOnLoad>False</pauseOnLoad>", "<pauseOnError>False</pauseOnError>",
		"<automaticPauseMode>Never</automaticPauseMode>", "<langFolderName>English</langFolderName>", "<volumeMaster>0</volumeMaster>",
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("Prefs.xml lacks %s:\n%s", want, b)
		}
	}
}

// 20 §2 "Decision": the log's last non-empty line skips Unity's "(Filename: …" lines and is
// cut to 300 characters; the load marker counts only as "Loading game from file … with mods".
func TestRule20LogTailLastLineAndMarkers(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	var tail logTail
	long := strings.Repeat("x", 400)
	tail.lines([]byte(long+"\r\n(Filename: C:\\x.cpp Line: 1)\r\n\r\n"), now)
	if r := []rune(tail.last); len(r) != 300 || !strings.HasSuffix(tail.last, "...") || !strings.HasPrefix(tail.last, "xxx") {
		t.Fatalf("last line %q (%d runes)", tail.last, len(r))
	}
	tail.lines([]byte("Loading game from file Colony\n"), now)
	if !tail.saveAt.IsZero() {
		t.Fatal("a load line without \" with mods\" counted as the load marker")
	}
	tail.lines([]byte("Loading game from file Colony with mods:\n"), now)
	if tail.saveAt.IsZero() || !tail.newAt.IsZero() {
		t.Fatalf("markers new %v save %v", tail.newAt, tail.saveAt)
	}
}

// 20 §2 "Saves and ticks": arrival with ticks is an Autosave*.rws written after launch whose
// size has not changed for 1 s; an autosave older than the launch does not count.
func TestRule20AutosaveArrival(t *testing.T) {
	dir := t.TempDir()
	launch := time.Now().Add(-time.Minute)
	old := filepath.Join(dir, "Autosave-9.rws")
	if err := os.WriteFile(old, []byte("an earlier run's autosave"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := launch.Add(-time.Hour)
	if err := os.Chtimes(old, before, before); err != nil {
		t.Fatal(err)
	}
	var a autosave
	now := time.Now()
	for i := range 3 {
		if done, err := a.check(dir, launch, now.Add(time.Duration(i)*2*time.Second)); err != nil || done {
			t.Fatalf("an autosave from before the launch counted: %v %v", done, err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "Autosave-1.rws"), []byte("<savegame/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if done, _ := a.check(dir, launch, now); done {
		t.Fatal("arrived on the first sight of the autosave")
	}
	if done, _ := a.check(dir, launch, now.Add(500*time.Millisecond)); done {
		t.Fatal("arrived before the size was steady for 1 s")
	}
	if done, _ := a.check(dir, launch, now.Add(time.Second)); !done {
		t.Fatal("no arrival after the size was steady for 1 s")
	}
}

package app

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// TestRule16RecordingWatch: the game of a recording is stopped when Archo Monitor has said
// no step for a minute with a window open, whatever else its log gets meanwhile (that window
// is left out as hung), when it stays at
// the menu without opening one, and when it does not quit after the last; while the game
// loads only the run's own limit counts (16 §2.9).
func TestRule16RecordingWatch(t *testing.T) {
	t.Parallel()
	now := time.Now()
	r := &recordingRun{now: func() time.Time { return now }, skip: map[string]bool{"b.mod\tB": true}}
	dir := t.TempDir()
	if err := r.prepare(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dir + "/" + recordSkipFile); string(b) != "b.mod\tB\n" {
		t.Fatalf("skip file %q", b)
	}
	say := func(kind, context string) {
		t.Helper()
		f, err := os.OpenFile(r.log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		fmt.Fprintf(f, `{"timestamp":"2026-12-22 10:00:00.000","context":{%s},"source":"archo-monitor","kind":"%s"}`+"\n", context, kind)
	}
	want := func(what, status string) {
		t.Helper()
		if got := r.watch(); got != status {
			t.Fatalf("%s: %q, want %q", what, got, status)
		}
	}
	want("no log yet", "")
	say("session", `"session":"s","version":"0.19.0"`)
	want("loading", "")
	now = now.Add(20 * time.Minute)
	want("a long load", "")
	say("settings", `"settings":[]`)
	want("at the menu", "")
	now = now.Add(recordBegins + time.Second)
	want("no window opens", "no-recorder")
	say("record-step", `"recordStep":{"step":"begin","of":2}`)
	say("record-step", `"recordStep":{"step":"window","n":1,"of":2,"packageId":"a.mod","class":"A"}`)
	want("a window opens", "")
	opened := now
	now = now.Add(recordHung - time.Second)
	say("memory", `"memory":{"phase":"menu","after":60}`)
	want("another line of the log, the window still open", "")
	if !r.last.Equal(opened) {
		t.Fatalf("a line that is no step moved the last step by %v", r.last.Sub(opened))
	}
	now = now.Add(2 * time.Second)
	want("a window hangs", "hung")
	if n, sk := r.outcome("hung", false); n != 0 || len(sk) != 1 || sk[0].Why != SkipHung {
		t.Fatalf("outcome %d %+v", n, sk)
	}
	if n, sk := r.outcome("exited", true); n != 0 || len(sk) != 0 {
		t.Fatalf("stopped by the player: %d %+v", n, sk)
	}
	say("settings-window", `"window":{"packageId":"a.mod","class":"A","controls":[{"kind":"label","label":"x"}]}`)
	say("record-step", `"recordStep":{"step":"done","n":1,"of":1}`)
	want("done", "")
	now = now.Add(recordQuits + time.Second)
	want("the game does not quit", "done")
	if n, sk := r.outcome("done", false); n != 1 || len(sk) != 0 {
		t.Fatalf("outcome %d %+v", n, sk)
	}
}

// TestRecordNotBegunSteam: a run that ended because a Mod loaded Steam's library says that a
// Mod did it, not only that the run was stopped.
func TestRecordNotBegunSteam(t *testing.T) {
	err := recordNotBegun(&TestRunReport{Status: "steam-touched", LogPath: "Player.log"}, &recordingRun{})
	if !strings.Contains(err.Error(), "a Mod in the list loaded Steam's library") || !strings.Contains(err.Error(), "Player.log") {
		t.Error(err)
	}
	err = recordNotBegun(&TestRunReport{Status: "steam-touched", SteamMods: []string{"Weapons"}, LogPath: "Player.log"}, &recordingRun{})
	if !strings.Contains(err.Error(), "names that library: Weapons.") {
		t.Error(err)
	}
}

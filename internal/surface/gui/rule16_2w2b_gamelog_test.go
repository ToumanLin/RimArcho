//go:build windows || cgo

package gui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule162W2LiveLogWarmCadence: while the game runs, the window keeps its log analysed in
// the background, first when Live sees the game and then at most once a minute; after the
// exit it analyses the log once more and drops the kept state (16 §2.10, 06 §5).
func TestRule162W2LiveLogWarmCadence(t *testing.T) {
	e, s, events := fixture(t)
	running := true
	exe := filepath.Join(e.Game, "RimWorldWin64.exe")
	e.App.GameProbe = func(root string) *app.GameRun {
		if !running || root != e.Game {
			return nil
		}
		return &app.GameRun{PID: 4343, Exe: exe, Started: time.Now().Add(-time.Minute)}
	}
	if !s.Workspace(1) {
		t.Fatal("workspace rejected")
	}
	if r := environmentResult(t, events, 1); r.Error != "" || r.Stale {
		t.Fatalf("workspace: %+v", r)
	}
	e.WriteFile(filepath.Join(e.UserData, "Player.log"), "RimWorld 1.6.4633 rev1\n\nCould not load Texture2D at 'Things/Alpha'\n\n")
	warm := func() (string, time.Time) {
		s.warm.jobs.Wait()
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.warm.path, s.warm.at
	}
	if l, err := s.Live(); err != nil || !l.Running {
		t.Fatalf("live: %+v %v", l, err)
	}
	path, first := warm()
	if path == "" || first.IsZero() {
		t.Fatal("the first Live that sees the game did not start a background analysis")
	}
	if _, err := s.Live(); err != nil {
		t.Fatal(err)
	}
	if _, at := warm(); !at.Equal(first) {
		t.Fatal("a second poll within the minute analysed the log again")
	}
	// a minute later (the same workspace read): another catch-up
	s.mu.Lock()
	s.warm.at = s.warm.at.Add(-liveWarmEvery - time.Second)
	back := s.warm.at
	s.mu.Unlock()
	if _, err := s.Live(); err != nil {
		t.Fatal(err)
	}
	if _, at := warm(); !at.After(back) {
		t.Fatal("no catch-up a minute after the last one")
	}
	// the exit: the kept log is analysed once more and forgotten
	running = false
	if l, err := s.Live(); err != nil || l.Running {
		t.Fatalf("after the exit: %+v %v", l, err)
	}
	if p, _ := warm(); p != "" {
		t.Fatalf("the exit kept %q", p)
	}
}

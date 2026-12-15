package gametest

import (
	"slices"
	"testing"
	"time"
)

// TestSaveRunPhases: a save run tells how far it is once per phase and never goes back:
// loading at the save's load marker, loaded once the log has been quiet LoadedQuiet since,
// exited when the game ends; a game that exits while loading skips loaded (19 §10's steps).
func TestSaveRunPhases(t *testing.T) {
	t.Parallel()
	var got []string
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	g := &gameRun{o: Options{Save: "Colony.rws", OnPhase: func(p string) { got = append(got, p) }}}
	g.tellPhase(at) // before the marker: nothing
	g.tail.saveAt, g.tail.lastWrite = at, at
	g.tellPhase(at.Add(time.Second))
	g.tellPhase(at.Add(2 * time.Second))
	g.tellPhase(at.Add(LoadedQuiet))
	g.tellPhase(at.Add(LoadedQuiet + time.Second))
	g.tell(3, PhaseExited)
	g.tell(3, PhaseExited)
	if want := []string{PhaseLoading, PhaseLoaded, PhaseExited}; !slices.Equal(got, want) {
		t.Fatalf("phases %v, want %v", got, want)
	}

	got = nil
	g = &gameRun{o: Options{Save: "Colony.rws", OnPhase: func(p string) { got = append(got, p) }}}
	g.tail.saveAt, g.tail.lastWrite = at, at
	g.tellPhase(at.Add(time.Second))
	g.tell(3, PhaseExited)
	g.tellPhase(at.Add(time.Minute)) // after the exit: never back
	if want := []string{PhaseLoading, PhaseExited}; !slices.Equal(got, want) {
		t.Fatalf("an exit while loading: %v, want %v", got, want)
	}
}

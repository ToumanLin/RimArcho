package app

import (
	"path/filepath"
	"testing"
)

// A game folder matches its own processes only: "RimWorld2" is not inside "RimWorld".
func TestProcessIn(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a := filepath.Join(root, "RimWorld")
	b := filepath.Join(root, "RimWorld2")
	procs := []*GameRun{{PID: 2, Exe: filepath.Join(b, "RimWorldWin64.exe")}, {PID: 1, Exe: filepath.Join(a, "RimWorldWin64.exe")}}
	if r := processIn(procs, a); r == nil || r.PID != 1 {
		t.Fatalf("game folder a: %+v", r)
	}
	if r := processIn(procs, b); r == nil || r.PID != 2 {
		t.Fatalf("game folder b: %+v", r)
	}
	if r := processIn(procs, filepath.Join(root, "Other")); r != nil {
		t.Fatalf("no game: %+v", r)
	}
	if r := processIn(procs, ""); r != nil {
		t.Fatal("a Game Config without a game folder has no game")
	}
}

// A name-matched process whose path Windows could not read cannot establish exit (09 §4).
func TestUnreadableGameCandidate(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	missing := &GameRun{PID: 42}
	other := &GameRun{Exe: filepath.Join(t.TempDir(), "RimWorld.exe")}
	runs := []*GameRun{missing, other}
	if processIn(runs, root) != unknownGame {
		t.Fatal("an incomplete list reported the game gone")
	}
	known := &GameRun{PID: 43, Exe: filepath.Join(root, "RimWorld.exe")}
	if processIn(append(runs, known), root) != known {
		t.Fatal("unknown candidate hid a known game")
	}
	if processIn([]*GameRun{other}, root) != nil {
		t.Fatal("unrelated process blocked the game")
	}
}

package app_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// Mod library, first open (18 §2): the packageId duplicates of each game's Mods/ are read on
// goroutines of their own while the copies' looks are read. The roots to read are a list,
// not the map those goroutines fill: ranging over the map while they wrote to it was a data
// race (CI's race job, 01e9a083). This test has sixteen games' Mods/ to read so that
// `go test -race` sees it (6 runs in 6 with the map ranged, on Windows); without -race it
// checks the first open still works.
func TestLibraryFirstOpenReadsSeveralModsRoots(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Own0"), testkit.Sample("tester.own0", "Own0"))
	var games []string
	for i := 1; i <= 16; i++ {
		g := e.OtherGame(fmt.Sprintf("Game%d", i), "1.5.4409 rev1118")
		e.WriteMod(filepath.Join(g, "Mods", fmt.Sprintf("Own%d", i)), testkit.Sample(fmt.Sprintf("tester.own%d", i), fmt.Sprintf("Own%d", i)))
		name := fmt.Sprintf("game%d", i)
		e.MustRun("env", "add", name, "--game", g, "--saves", "own")
		e.MustRun("env", "use", name)
		e.MustRun("scan")
		games = append(games, g)
	}
	e.MustRun("env", "use", "main")
	e.MustRun("scan")
	// the other games' Mods/ gone since the scan: their reads fail at once, with no file read
	// that would order them after this goroutine's own (on Windows a read after a stat
	// orders the two for the race detector, which then misses the race)
	for _, g := range games {
		e.Remove(filepath.Join(g, "Mods"))
	}
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	if lib == nil {
		t.Fatal("no library")
	}
}
